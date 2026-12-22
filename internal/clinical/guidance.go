package clinical

import (
	"github.com/ctlplne/healthctl/internal/evidence"
	"slices"
)

type guidanceFile struct {
	Review contentReview `json:"review"`
	Pack   evidence.Pack `json:"pack"`
}

var guidance = func() guidanceFile {
	var doc guidanceFile
	const name = "in-guidance.json"
	readContentFile(name, &doc)
	if err := evidence.ValidateDirectory(doc.Pack, func(id string) bool { return pathwayByID(id) != nil }); err != nil {
		contentFail(name, "%v", err)
	}
	return doc
}()

type Guidance struct {
	Version string                  `json:"version"`
	Status  string                  `json:"status"`
	Links   []evidence.GuidanceLink `json:"links"`
}

// Use only checklists selected by the application. No free text, query,
// patient identifiers or model output is interpolated into a link.
func (e *Encounter) IndianGuidance() *Guidance {
	out := Guidance{Version: guidance.Pack.Version, Status: guidance.Review.Status}
	for _, entry := range guidance.Pack.Links {
		for _, p := range e.Pathways {
			if slices.Contains(entry.Checklists, p.ID) {
				link := entry
				link.Checklists = slices.Clone(link.Checklists)
				out.Links = append(out.Links, link)
				break
			}
		}
	}
	if len(out.Links) == 0 {
		return nil
	}
	return &out
}
