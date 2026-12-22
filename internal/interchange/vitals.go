package interchange

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
)

// VitalBundle returns the current readings for one visit. Patient references
// are specific to this encounter. Never assert a specimen or method for glucose.
func VitalBundle(visit string, fictional bool, rows []clinical.Observation) (resource, error) {
	loinc := map[string]string{"blood_pressure": "85354-9", "height": "8302-2", "weight": "29463-7", "temperature": "8310-5", "respiratory_rate": "9279-1", "pulse": "8867-4", "oxygen_saturation": "2708-6"}
	ucum := map[string]string{"mmHg": "mm[Hg]", "°C": "Cel", "°F": "[degF]", "in": "[in_i]", "lb": "[lb_av]", "beats/min": "/min", "breaths/min": "/min", "cm": "cm", "kg": "kg", "%": "%", "mmol/L": "mmol/L", "mg/dL": "mg/dL"}
	if len(rows) == 0 || visit == "" {
		return nil, errors.New("missing visit or readings")
	}
	label := "Experimental, unverified measurements. No history, warnings or clinical interpretation included."
	if fictional {
		label = "Fictional rehearsal. " + label
	}
	patient := uuid(visit + "/measurement-subject")
	entries := []resource{entry(patient, resource{"id": patient, "resourceType": "Patient", "text": narrative([]string{label, "Visit-specific anonymous reference. Check the source visit before use."})})}
	code := func(id string) resource {
		return resource{"coding": []resource{{"system": "http://loinc.org", "code": id}}}
	}
	old := map[int]bool{}
	for i, r := range rows {
		if r.Revision != i+1 || r.Replaces < 0 || r.Replaces > i || r.Replaces > 0 && (old[r.Replaces] || rows[r.Replaces-1].Kind != r.Kind) {
			return nil, errors.New("inconsistent corrections")
		}
		old[r.Replaces] = true
	}
	for _, r := range rows {
		if old[r.Revision] {
			continue
		}
		id := uuid(fmt.Sprintf("%s/reading/%d", visit, r.Revision))
		status := "final"
		if r.Replaces > 0 {
			status = "corrected"
		}
		note := fmt.Sprintf("%s Entry %d. %s. Context %s.", label, r.Revision, r.Author, r.Context)
		o := resource{"resourceType": "Observation", "id": id, "subject": ref(patient), "status": status, "effectiveDateTime": r.Measured.UTC().Format(time.RFC3339), "issued": r.Recorded.UTC().Format(time.RFC3339), "note": []resource{{"text": note}}}
		cat := "vital-signs"
		if r.Kind == "glucose" {
			o["code"] = resource{"text": "Glucose, specimen and method unspecified"}
			cat = "laboratory"
		} else if x := loinc[r.Kind]; x != "" {
			o["code"] = code(x)
		} else {
			return nil, errors.New("unknown measurement")
		}
		o["category"] = []resource{{"coding": []resource{{"system": "http://terminology.hl7.org/CodeSystem/observation-category", "code": cat}}}}
		q := func(n string) resource {
			return resource{"value": json.Number(n), "unit": r.Unit, "system": "http://unitsofmeasure.org", "code": ucum[r.Unit]}
		}
		if ucum[r.Unit] == "" {
			return nil, errors.New("unknown measurement unit")
		}
		if r.Kind == "blood_pressure" {
			a, b, ok := strings.Cut(r.Value, "/")
			if !ok {
				return nil, errors.New("incomplete blood pressure")
			}
			o["component"] = []resource{{"code": code("8480-6"), "valueQuantity": q(a)}, {"code": code("8462-4"), "valueQuantity": q(b)}}
		} else {
			o["valueQuantity"] = q(r.Value)
		}
		entries = append(entries, entry(id, o))
	}
	return resource{"resourceType": "Bundle", "type": "collection", "id": uuid(fmt.Sprintf("%s/readings/%d", visit, len(rows))), "entry": entries}, nil
}
