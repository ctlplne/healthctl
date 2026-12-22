package clinical

import "time"

// Observation is a recorded measurement, separate from patient-reported history.
type Observation struct {
	RequestID string    `json:"requestId"`
	Revision  int       `json:"revision"`
	Replaces  int       `json:"replaces,omitempty"`
	Author    string    `json:"author"`
	Recorded  time.Time `json:"recorded"`
	Measured  time.Time `json:"measured"`
	Context   string    `json:"context"`
	Kind      string    `json:"kind"`
	Unit      string    `json:"unit"`
	Value     string    `json:"value"`
}
