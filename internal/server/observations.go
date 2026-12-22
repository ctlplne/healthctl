package server

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ctlplne/healthctl/internal/interchange"
	"github.com/ctlplne/healthctl/internal/store"
)

const roleVitals = "vitals"

func (s *Server) observationRoutes(m *http.ServeMux) {
	s.route(m, "PUT /api/clinic/visits/{id}/observer", true, s.sensitive(s.assignObserver))
	s.route(m, "GET /api/clinic/visits/{id}/measurements/fhir", true, s.sensitive(s.measurementExport))
	s.route(m, "GET /api/clinic/visits/{id}/measurements", true, s.observations)
	s.route(m, "POST /api/clinic/visits/{id}/measurements", true, s.observations)
}

var measurementUnits = map[string][]string{
	"blood_pressure": {"mmHg"}, "pulse": {"beats/min"}, "temperature": {"°C", "°F"}, "oxygen_saturation": {"%"}, "respiratory_rate": {"breaths/min"}, "height": {"cm", "in"}, "weight": {"kg", "lb"}, "glucose": {"mg/dL", "mmol/L"},
}
var reading = regexp.MustCompile(`^(0|[1-9][0-9]{0,4})([.][0-9]{1,3})?$`)

func validReading(v store.Observation) bool {
	unitOK := false
	for _, unit := range measurementUnits[v.Kind] {
		if v.Unit == unit {
			unitOK = true
		}
	}
	if !unitOK || !requestID.MatchString(v.RequestID) || v.Measured.IsZero() || v.Measured.After(time.Now().Add(2*time.Minute)) {
		return false
	}
	switch v.Context {
	case "resting", "after activity", "seated", "standing", "lying", "fasting", "after food", "random", "unspecified":
	default:
		return false
	}
	parts := strings.Split(v.Value, "/")
	if (v.Kind == "blood_pressure" && len(parts) != 2) || (v.Kind != "blood_pressure" && len(parts) != 1) {
		return false
	}
	for _, part := range parts {
		if !reading.MatchString(part) {
			return false
		}
		n, _ := strconv.ParseFloat(part, 64)
		if (v.Kind == "oxygen_saturation" && n > 100) || ((v.Kind == "height" || v.Kind == "weight") && n == 0) {
			return false
		}
	}
	return true
}
func (s *Server) observations(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx := r.Context()
	c := callerOf(ctx)
	id := r.PathValue("id")
	if c.Role != roleClinician && c.Role != roleVitals {
		return errForbidden
	}
	if r.Method == "GET" {
		if c.Role != roleClinician {
			return errForbidden
		}
		if err := s.assigned(ctx, c, id); err != nil {
			return err
		}
		entries, err := s.Store.Measurements(ctx, owner, c.Account, id)
		if err != nil {
			return err
		}
		emit(w, 200, object{"entries": entries})
		return nil
	}
	var v store.Observation
	if err := decode(w, r, &v); err != nil {
		return err
	}
	if v.Author != "" || !v.Recorded.IsZero() || !validReading(v) {
		return bad("Check the measurement, units, context and time. Enter blood pressure as two numbers separated by a slash.")
	}
	if c.Role == roleVitals && v.Replaces != 0 {
		return errForbidden
	}
	v.Author = c.actor()
	revision, err := s.Store.RecordMeasurement(ctx, owner, c.Account, id, c.Role == roleClinician, v)
	if err == sql.ErrNoRows {
		return errForbidden
	}
	if err != nil {
		return err
	}
	emit(w, 200, object{"revision": revision})
	return nil
}

func (s *Server) measurementExport(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx := r.Context()
	c := callerOf(ctx)
	if c.Role != roleClinician {
		return errForbidden
	}
	id := r.PathValue("id")
	if err := s.assigned(ctx, c, id); err != nil {
		return err
	}
	revision, err := strconv.Atoi(r.URL.Query().Get("revision"))
	if err != nil || revision < 1 {
		return bad("Open and check the current readings before export.")
	}
	rows, err := s.Store.Measurements(ctx, owner, c.Account, id)
	if err != nil {
		return err
	}
	if len(rows) != revision {
		return store.ErrConflict
	}
	for _, v := range rows {
		if !validReading(v) {
			return store.ErrConflict
		}
	}
	bundle, err := interchange.VitalBundle(id, owner == evaluationID, rows)
	if err != nil {
		return err
	}
	data, err := json.Marshal(bundle)
	if err != nil {
		return err
	}
	res, err := s.Store.DB.ExecContext(ctx, `INSERT INTO audit_events(owner_id,actor,event,patient_id)
 SELECT owner_id,$1,'measurement_export',patient_id FROM visits WHERE owner_id=$2 AND id=$3 AND clinician_id=$4 AND observation_revision=$5`, c.actor(), owner, id, c.Account, revision)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return store.ErrConflict
	}
	w.Header().Set("Content-Type", "application/fhir+json")
	w.Header().Set("Content-Disposition", `attachment; filename="healthctl-measurements.json"`)
	_, err = w.Write(data)
	return err
}
