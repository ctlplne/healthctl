package server

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/ctlplne/healthctl/internal/clinical"
	"github.com/ctlplne/healthctl/internal/store"
)

func (s *Server) bmi(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx := r.Context()
	c := callerOf(ctx)
	if c.Role != roleOwner && c.Role != roleClinician {
		return errForbidden
	}
	e, err := s.Store.Get(ctx, owner, r.PathValue("id"))
	if err != nil {
		return err
	}
	if !e.Demo {
		return errForbidden
	}
	var rows []store.Observation
	role := "personal"
	if c.Role == roleClinician {
		role = "clinician"
		visit, _, err := s.Store.VisitForEncounter(ctx, owner, e.ID)
		if err != nil {
			return err
		}
		rows, err = s.Store.Measurements(ctx, owner, c.Account, visit)
		if err != nil {
			return err
		}
	}
	current := map[int]store.Observation{}
	for _, v := range rows {
		delete(current, v.Replaces)
		if v.Kind == "height" || v.Kind == "weight" {
			current[v.Revision] = v
		}
	}
	var in struct {
		Revision       int
		RequestID      string
		Height, Weight struct {
			Value       string
			Unit        string
			Observation int
		}
	}
	var result *clinical.ArithmeticResult
	if r.Method == "POST" {
		if err = decode(w, r, &in); err != nil {
			return err
		}
		if e.Revision != in.Revision {
			return store.ErrConflict
		}
		if !requestID.MatchString(in.RequestID) {
			return bad("Use a valid receipt ID.")
		}
		inputs := map[string]clinical.NumberInput{}
		for kind, x := range map[string]struct {
			Value       string
			Unit        string
			Observation int
		}{"height": in.Height, "weight": in.Weight} {
			source := "user"
			if c.Role == roleClinician {
				row, ok := current[x.Observation]
				if !ok || row.Kind != kind || x.Value != "" || x.Unit != "" {
					return bad("Select a current " + kind + " measurement.")
				}
				x.Value, x.Unit = row.Value, row.Unit
				source = fmt.Sprintf("measurement %d · %s", row.Revision, row.Author)
			} else if x.Observation != 0 {
				return errForbidden
			}
			if !reading.MatchString(x.Value) {
				return bad("Enter a numeric " + kind + ".")
			}
			n, _ := strconv.ParseFloat(x.Value, 64)
			inputs[kind] = clinical.NumberInput{Value: n, Source: source, Unit: x.Unit}
		}
		computed, err := e.ExerciseBMI(role, len(rows), inputs["height"], inputs["weight"])
		if err != nil {
			return bad(err.Error())
		}
		result = &computed
	}
	history, err := s.Store.Arithmetic(ctx, owner, c.Account, e.Revision, e.ID, c.actor(), in.RequestID, result)
	if err != nil {
		return err
	}
	for i, v := range history {
		history[i].Outdated = e.ScopeReason != "" || v.Outdated || !v.Data.Current(e.ConfirmedRevision, len(rows)) || e.ConfirmedRevision != e.HistoryRevision
	}
	emit(w, 200, object{"history": history, "measurements": current, "revision": e.Revision})
	return nil
}

// The worksheet is a fixed set of software examples in the fictional clinic
// only. It cannot load a chart, accept supplied values or activate an instrument.
func (s *Server) scoreExamples(w http.ResponseWriter, r *http.Request, owner int) error {
	c := callerOf(r.Context())
	if owner != evaluationID || c.Owner != evaluationID || c.Role != roleClinician || c.Account < 1 {
		return errForbidden
	}
	if r.URL.RawQuery != "" || r.ContentLength != 0 {
		return bad("These examples do not accept records or inputs.")
	}
	examples, err := clinical.RehearseScores()
	if err != nil {
		return err
	}
	emit(w, 200, object{"simulation": true, "examples": examples})
	return nil
}
