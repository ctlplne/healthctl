package evidence

import (
	"errors"
	"net/url"
	"strings"
	"time"
)

// GuidanceLink is a pointer to a publisher. It is deliberately a distinct
// type from Passage. It has no wording, claims, model or indexing rights.
type GuidanceLink struct {
	Kind       string   `json:"kind"`
	ID         string   `json:"id"`
	Publisher  string   `json:"publisher"`
	Title      string   `json:"title"`
	URL        string   `json:"url"`
	Verified   string   `json:"verified"`
	Checklists []string `json:"checklists"`
}

// ValidateDirectory accepts a built-in directory only. Accepting a URL
// from an uploaded pack would turn a local brief into an arbitrary link.
func ValidateDirectory(p Pack, known func(string) bool) error {
	invalid := errors.New("invalid link directory")
	if known == nil || p.ID != "in-guidance" || !ValidID(p.Version) || p.Access != nil || len(p.Passages) != 0 || len(p.Links) < 1 || len(p.Links) > 100 || !bounded(p.Title, 150) {
		return invalid
	}
	hosts := map[string]string{"ICMR": "www.icmr.gov.in", "NCDC": "ncdc.mohfw.gov.in", "Central TB Division": "tbcindia.mohfw.gov.in"}
	seen := map[string]bool{}
	for _, entry := range p.Links {
		u, err := url.Parse(entry.URL)
		if err != nil || !webAddress(entry.URL) || u.Host != hosts[entry.Publisher] || u.Port() != "" || u.Path == "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(entry.URL, " \t\r\n") {
			return invalid
		}
		d, err := time.Parse(time.DateOnly, entry.Verified)
		if err != nil || d.After(time.Now().UTC()) || entry.Kind != "link" || !ValidID(entry.ID) || seen[entry.ID] || !bounded(entry.Title, 140) || strings.ContainsAny(entry.Title, "\r\n") || len(entry.Checklists) == 0 {
			return invalid
		}
		seen[entry.ID] = true
		used := map[string]bool{}
		for _, id := range entry.Checklists {
			if !known(id) || used[id] {
				return invalid
			}
			used[id] = true
		}
	}
	return nil
}
