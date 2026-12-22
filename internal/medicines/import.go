package medicines

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

// Import reads the documented one-product-per-row export profile. A site must
// first verify its column mapping and INN names. No free text decomposition.
func Import(header, rows io.Reader) ([]byte, error) {
	p, err := readMetadata(header)
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(rows, (32<<20)+1))
	if err != nil || len(b) > 32<<20 || !utf8.Valid(b) {
		return nil, errors.New("unreadable or oversized table")
	}
	reader := csv.NewReader(bytes.NewReader(b))
	fields, err := reader.Read()
	if err != nil || !slices.Equal(fields, []string{"id", "brand", "aliases", "form", "code", "ingredients"}) {
		return nil, errors.New("expected id,brand,aliases,form,code,ingredients")
	}
	counts := map[string]int{}
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		line, _ := reader.FieldPos(0)
		item := Product{ID: row[0], Brand: row[1], Form: row[3], Code: row[4], SourceRow: line}
		if row[2] != "" {
			item.Aliases = strings.Split(row[2], "|")
		}
		for _, component := range strings.Split(row[5], "|") {
			parts := strings.Split(component, ":")
			if len(parts) != 3 {
				return nil, fmt.Errorf("row %d requires explicit ingredient, strength and unit", line)
			}
			item.Ingredients = append(item.Ingredients, Ingredient{strings.ToLower(strings.TrimSpace(parts[0])), strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2])})
		}
		counts[key(item.Brand)]++
		p.Products = append(p.Products, item)
	}
	for i := range p.Products {
		p.Products[i].CompositionCount = counts[key(p.Products[i].Brand)]
	}
	out, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return nil, err
	}
	out = append(out, '\n')
	if _, err := Load(out); err != nil {
		return nil, err
	}
	return out, nil
}

func readMetadata(header io.Reader) (Pack, error) {
	var p Pack
	raw, err := io.ReadAll(io.LimitReader(header, 65537))
	if err != nil || len(raw) > 65536 || !utf8.Valid(raw) {
		return p, errors.New("invalid pack metadata size or encoding")
	}
	meta := json.NewDecoder(bytes.NewReader(raw))
	meta.DisallowUnknownFields()
	if err := meta.Decode(&p); err != nil || meta.Decode(new(any)) != io.EOF || p.Products != nil {
		return p, errors.New("invalid pack metadata")
	}
	return p, validateMetadata(p)
}

// ImportCDCI requires a reviewed mapping to the product table used by
// Import. Unlike an uncoded local formulary, every row must have a code.
func ImportCDCI(header, rows io.Reader) ([]byte, error) {
	data, err := Import(header, rows)
	if err != nil {
		return nil, err
	}
	var p Pack
	if json.Unmarshal(data, &p) != nil || p.Region != "IN" {
		return nil, errors.New("expected India pack")
	}
	seen := map[string]bool{}
	for _, item := range p.Products {
		if !keyPattern.MatchString(item.Code) || seen[item.Code] {
			return nil, fmt.Errorf("missing, invalid or repeated source code at row %d", item.SourceRow)
		}
		seen[item.Code] = true
	}
	return data, nil
}
