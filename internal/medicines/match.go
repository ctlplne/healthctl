// Package medicines resolves explicit selections against immutable local data.
// The compiled catalog is entirely fictional. No clinical activation path.
package medicines

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

type Ingredient struct {
	Name     string `json:"name"`
	Strength string `json:"strength"`
	Unit     string `json:"unit"`
}
type Product struct {
	ID               string       `json:"id"`
	Brand            string       `json:"brand"`
	Aliases          []string     `json:"aliases"`
	Form             string       `json:"form"`
	CompositionCount int          `json:"compositionCount"`
	Ingredients      []Ingredient `json:"ingredients"`
	SourceRow        int          `json:"sourceRow"`
	Code             string       `json:"code,omitempty"`
}
type Source struct {
	Publisher   string `json:"publisher"`
	URL         string `json:"url"`
	Retrieved   string `json:"retrieved"`
	License     string `json:"license"`
	LicenseURL  string `json:"licenseUrl"`
	Attribution string `json:"attribution"`
}
type Review struct {
	Status     string `json:"status"`
	Owner      string `json:"owner"`
	Population string `json:"population"`
	Reassess   string `json:"reassess"`
}
type Pack struct {
	ID       string    `json:"id"`
	Region   string    `json:"region"`
	Version  string    `json:"version"`
	Title    string    `json:"title"`
	Source   Source    `json:"source"`
	Review   Review    `json:"review"`
	Products []Product `json:"products"`
}
type item struct {
	product     Product
	keys, exact []string
}
type Catalog struct {
	pack   Pack
	digest string
	index  []item
}
type Candidate struct {
	Product
	Choice string `json:"choice"`
	Label  string `json:"label"`
	Score  int    `json:"score"`
}
type Link struct {
	PackID      string       `json:"packId"`
	Version     string       `json:"version"`
	Hash        string       `json:"hash"`
	ProductID   string       `json:"productId,omitempty"`
	Code        string       `json:"code,omitempty"`
	Row         int          `json:"row,omitempty"`
	Ingredients []Ingredient `json:"ingredients,omitempty"`
	Status      string       `json:"status"`
	SelectedBy  string       `json:"selectedBy"`
	Description string       `json:"description"`
}

//go:embed fictional.json
var fixture []byte
var Fixture = func() *Catalog {
	c, err := Load(fixture)
	if err != nil {
		panic(err)
	}
	return c
}()
var keyPattern = regexp.MustCompile("^[a-zA-Z0-9._-]{1,80}$")
var decimal = regexp.MustCompile("^(0|[1-9][0-9]*)([.][0-9]+)?$")

func clean(values ...string) bool {
	for _, s := range values {
		if strings.TrimSpace(s) == "" || len(s) > 512 || strings.IndexFunc(s, unicode.IsControl) != -1 {
			return false
		}
	}
	return true
}
func key(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' {
			return unicode.ToLower(r)
		}
		return -1
	}, norm.NFKC.String(s))
}
func validateMetadata(p Pack) error {
	s, r := p.Source, p.Review
	_, e := time.Parse(time.DateOnly, s.Retrieved)
	_, u := time.Parse(time.DateOnly, r.Reassess)
	if e != nil || u != nil || r.Reassess <= s.Retrieved || r.Status != "development" || !keyPattern.MatchString(p.ID) || !keyPattern.MatchString(p.Version) || !clean(p.Title, s.Publisher, s.URL, s.License, s.LicenseURL, s.Attribution, r.Owner, r.Population) {
		return errors.New("incomplete source, version or review")
	}
	switch p.Region {
	case "generic", "IN", "US":
	default:
		return errors.New("unsupported region")
	}
	return nil
}

func Load(data []byte) (*Catalog, error) {
	if len(data) > 32<<20 {
		return nil, errors.New("dictionary too large")
	}
	var p Pack
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&p) != nil || d.Decode(new(any)) != io.EOF {
		return nil, errors.New("invalid dictionary JSON")
	}
	if err := validateMetadata(p); err != nil {
		return nil, err
	}
	if len(p.Products) == 0 || len(p.Products) > 100000 {
		return nil, errors.New("invalid product count")
	}
	c := &Catalog{pack: p, digest: fmt.Sprintf("%x", sha256.Sum256(data))}
	ids := map[string]bool{}
	counts := map[string]int{}
	for _, v := range p.Products {
		counts[key(v.Brand)]++
	}
	for _, v := range p.Products {
		err := fmt.Errorf("invalid product at source row %d", v.SourceRow)
		if !keyPattern.MatchString(v.ID) || ids[v.ID] || v.SourceRow < 1 || !clean(v.Brand, v.Form) || key(v.Brand) == "" || counts[key(v.Brand)] != v.CompositionCount || len(v.Ingredients) < 1 || len(v.Ingredients) > 24 || len(v.Aliases) > 30 {
			return nil, err
		}
		ids[v.ID] = true
		it := item{product: v}
		for _, alias := range append([]string{v.Brand}, v.Aliases...) {
			if !clean(alias) || key(alias) == "" {
				return nil, err
			}
			it.keys = append(it.keys, key(alias))
		}
		seen := map[string]bool{}
		for _, a := range v.Ingredients {
			n, e := strconv.ParseFloat(a.Strength, 64)
			if !clean(a.Name, a.Strength, a.Unit) || !decimal.MatchString(a.Strength) || e != nil || n <= 0 || a.Name != strings.ToLower(a.Name) || seen[key(a.Name)] {
				return nil, err
			}
			seen[key(a.Name)] = true
			for _, name := range append([]string{a.Name}, it.keys...) {
				it.exact = append(it.exact, key(name+a.Strength), key(name+a.Strength+a.Unit))
			}
			it.exact = append(it.exact, key(a.Name))
		}
		c.index = append(c.index, it)
	}
	return c, nil
}
func near(x, y string) bool {
	// Never fuzzy-match a numeric strength.
	if strings.IndexFunc(x, unicode.IsDigit) >= 0 || strings.IndexFunc(y, unicode.IsDigit) >= 0 {
		return false
	}
	a, b := []rune(x), []rune(y)
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(a) < 5 || len(b) > len(a)+1 {
		return false
	}
	i := 0
	for i < len(a) && a[i] == b[i] {
		i++
	}
	if i == len(a) {
		return true
	}
	if len(a) == len(b) {
		i++
	}
	return string(a[i:]) == string(b[i+len(b)-len(a):])
}
func label(p Product) string {
	var names []string
	for _, i := range p.Ingredients {
		names = append(names, i.Name+" "+i.Strength+" "+i.Unit)
	}
	return p.Brand + " · " + strings.Join(names, " + ") + " · " + p.Form
}
func (c *Catalog) Match(s string) []Candidate {
	out := []Candidate{}
	if len(s) > 200 || key(s) == "" {
		return out
	}
	q := key(s)
	for _, it := range c.index {
		best := 0
		for _, k := range it.keys {
			if k == q {
				best = 100
			} else if near(k, q) {
				best = max(best, 70)
			}
		}
		for _, k := range it.exact {
			if k == q {
				best = max(best, 95)
			}
		}
		if best > 0 {
			v := it.product
			v.Ingredients = append([]Ingredient(nil), v.Ingredients...)
			v.Aliases = append([]string(nil), v.Aliases...)
			out = append(out, Candidate{Product: v, Choice: c.digest + "/" + v.ID, Score: best, Label: label(v)})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].ID < out[j].ID
	})
	return out[:min(5, len(out))]
}
func (c *Catalog) Choose(words, selection, actor string) (Link, error) {
	l := Link{PackID: c.pack.ID, Version: c.pack.Version, Hash: c.digest, SelectedBy: actor, Status: "unmatched", Description: "Not matched to a known product."}
	if selection == "" {
		return l, nil
	}
	if selection == "unknown" {
		l.Status = "uncertain"
		l.Description = "Composition not confirmed."
		return l, nil
	}
	for _, v := range c.Match(words) {
		if v.Choice != selection {
			continue
		}
		l.ProductID, l.Code, l.Row, l.Ingredients = v.ID, v.Code, v.SourceRow, v.Ingredients
		l.Status = "selected"
		l.Description = "Matched by " + actor + " from " + c.pack.Title + " v" + c.pack.Version + " · " + v.Label + ". Check the strip or prescription together. Actual use unverified."
		return l, nil
	}
	return Link{}, errors.New("choose a current suggestion or keep the original words")
}
