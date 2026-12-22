package clinical

import (
	"encoding/json"
	"fmt"
)

// PayloadVersion is the current version of the stored encounter payload.
//
//		1 (or absent): the original payload. Older model text could call the user
//		  "the patient", which was rewritten each time it was displayed.
//		2: that wording is rewritten once, when the payload is read, and display
//		  no longer changes stored text.
//	  3: private clinician checks in storage only. Never backfill historic checks.
const PayloadVersion = 3

// migrations upgrade a payload from the version before each key to that version.
var migrations = map[int]func(*Encounter){
	2: migrateWording,
	3: func(*Encounter) {},
}

type storedEncounter struct {
	*Encounter
	Checks []MedicineChecks `json:"privateMedicineChecks,omitempty"`
}

// EncodeEncounter is only for encrypted storage. A regular encoding must
// never disclose private checks through a visit session or public export.
func EncodeEncounter(e *Encounter) ([]byte, error) {
	return json.Marshal(storedEncounter{e, e.PrivateChecks})
}

// DecodeEncounter reads a stored payload and migrates it to PayloadVersion.
func DecodeEncounter(b []byte) (*Encounter, error) {
	var e Encounter
	stored := storedEncounter{Encounter: &e}
	if err := json.Unmarshal(b, &stored); err != nil {
		return nil, err
	}
	e.PrivateChecks = stored.Checks
	if e.PayloadVersion > PayloadVersion {
		return nil, fmt.Errorf("this record was saved by a newer version of healthctl (payload version %d)", e.PayloadVersion)
	}
	for v := max(e.PayloadVersion, 1) + 1; v <= PayloadVersion; v++ {
		migrations[v](&e)
		e.PayloadVersion = v
	}
	return &e, nil
}
