package evidence

import (
	"encoding/json"
	"errors"
	"time"
)

// Access is part of the immutable manifest. A local permission never
// implicitly grants use in a model prompt or a downloadable handoff.
type Access struct {
	Kind         string `json:"kind"`
	Audience     string `json:"audience"`
	Jurisdiction string `json:"jurisdiction"`
	Attribution  string `json:"attribution"`
	Index        bool   `json:"index"`
	Display      bool   `json:"display"`
	Model        bool   `json:"model"`
	Redistribute bool   `json:"redistribute"`
	Until        string `json:"until"`
	ReviewUntil  string `json:"reviewUntil,omitempty"`
	Supersedes   string `json:"supersedes,omitempty"`
}

func (a Access) current() bool {
	t, err := time.Parse(time.DateOnly, a.Until)
	now := time.Now().UTC()
	if err != nil || !a.Display || !a.Index || !now.Before(t) {
		return false
	}
	if a.ReviewUntil == "" {
		return true
	}
	deadline, err := time.Parse(time.DateOnly, a.ReviewUntil)
	return err == nil && now.Before(deadline)
}
func validateAccess(p Pack) error {
	a := p.Access
	if a == nil {
		return nil
	}
	if a.ReviewUntil != "" {
		if _, err := time.Parse(time.DateOnly, a.ReviewUntil); err != nil {
			return errors.New("use YYYY-MM-DD for the first day requiring renewed content review")
		}
	}
	_, err := time.Parse(time.DateOnly, a.Until)
	if err != nil || !bounded(a.Attribution, 500) || !bounded(a.Jurisdiction, 100) || (a.Kind != "licensed" && a.Kind != "public" && a.Kind != "institutional") || (a.Audience != "personal" && a.Audience != "clinic") || (a.Kind == "institutional" && a.Audience != "clinic") || (a.Supersedes != "" && (!ValidID(a.Supersedes) || a.Supersedes == p.Version)) {
		return errors.New("specify the collection kind, workspace, jurisdiction, attribution, predecessor and exclusive rights end date")
	}
	return nil
}

// Managed collections are interactive only. They cannot become embedded
// copies in a stored assessment or be disclosed to an inference service.
// Unscoped earlier local imports are confined to their installation owner.
const readable = `(origin='bundled'
 OR (NOT (manifest ? 'access') AND $2 IN ('personal','legacy'))
 OR (manifest->'access'->>'audience'=$2
     AND manifest->'access'->>'index'='true'
     AND manifest->'access'->>'display'='true'
     AND COALESCE(manifest->'access'->>'reviewUntil',manifest->'access'->>'until')>to_char(now() AT TIME ZONE 'UTC','YYYY-MM-DD')
     AND manifest->'access'->>'until'>to_char(now() AT TIME ZONE 'UTC','YYYY-MM-DD')))`

func verifyStored(raw []byte, hash string) (Pack, error) {
	var p Pack
	if json.Unmarshal(raw, &p) != nil || Validate(p) != nil {
		return Pack{}, ErrInvalid
	}
	canonical, err := json.Marshal(p)
	if err != nil || Hash(canonical) != hash {
		return Pack{}, ErrConflict
	}
	return p, nil
}
