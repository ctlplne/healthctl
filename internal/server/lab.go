package server

import (
	"crypto/hmac"
	"encoding/hex"
	"errors"
	"github.com/ctlplne/healthctl/internal/clinical"
	"net/http"
	"strconv"
	"time"

	"github.com/ctlplne/healthctl/internal/ehr"
	"github.com/ctlplne/healthctl/internal/store"
)

func (s *Server) testLab(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx, c := r.Context(), callerOf(r.Context())
	if c.Role != roleClinician {
		return errForbidden
	}
	id := r.PathValue("id")
	visit, patient, err := s.Store.VisitForEncounter(ctx, owner, id)
	if err != nil {
		return err
	}
	if err = s.assigned(ctx, c, visit); err != nil {
		return err
	}
	if r.Method == "GET" {
		history, err := s.Store.LabHistory(ctx, owner, c.Account, visit)
		if err != nil {
			return err
		}
		emit(w, 200, object{"history": history})
		return nil
	}
	var in struct {
		Message, Receipt string
		Revision         int
		Confirm          bool
	}
	if err = decode(w, r, &in); err != nil {
		return err
	}
	p, err := s.Store.Patient(ctx, owner, patient)
	if err != nil {
		return err
	}
	result, err := ehr.ParseORU(in.Message, p.RecordNumber, p.Name, p.BirthYear)
	reply := func(code, note string) error {
		if err := s.audit(ctx, c, "test_lab_"+code, id, patient); err != nil {
			return err
		}
		emit(w, 200, object{"status": code, "ack": ehr.LabACK(result.Control, code, token(8), time.Now()), "note": note})
		return nil
	}
	if err != nil {
		return reply("AR", err.Error())
	}
	// Reject duplicate identifiers instead of guessing which registration is right.
	patients, err := s.Store.Patients(ctx, owner)
	if err != nil {
		return err
	}
	for _, other := range patients {
		if other.ID != p.ID && other.RecordNumber == p.RecordNumber {
			return reply("AR", ehr.ErrLabIdentity.Error())
		}
	}
	digest, err := s.Store.Digest([]any{"preview-oru-1", browserSession(r), id, patient, in.Message, in.Revision})
	if err != nil {
		return err
	}
	if !in.Confirm {
		emit(w, 200, object{"status": "preview", "result": result, "receipt": hex.EncodeToString(digest)})
		return nil
	}
	supplied, err := hex.DecodeString(in.Receipt)
	if err != nil || !hmac.Equal(digest, supplied) {
		return reply("AE", "The preview changed. Load the result again and check it.")
	}
	duplicate, err := s.Store.AcceptLab(ctx, owner, c.Account, visit, in.Revision, result)
	if errors.Is(err, store.ErrLabConflict) {
		return reply("AE", "Conflicting control ID, order or correction. Check the original and its timestamps.")
	}
	if errors.Is(err, store.ErrConflict) {
		return reply("AE", "The result list changed or reached its limit. Reopen this visit.")
	}
	if err != nil {
		return err
	}
	if duplicate {
		return reply("AA", "Already received. No duplicate saved.")
	}
	return reply("AA", "Test result recorded. Prior documents are outdated. Review the visit before preparing a new draft.")
}

// Test messages are separate from confirmed personal report rows and
// never supply history facts, calculated flags or a follow-up interval.
func (s *Server) labComparison(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx, c := r.Context(), callerOf(r.Context())
	if c.Role != roleClinician {
		return errForbidden
	}
	source := r.PathValue("id")
	records, err := s.Store.AssignedResults(ctx, owner, c.Account, source)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	values := []object{}
	for _, entry := range records {
		if !seen[entry.Encounter] {
			if err = s.audit(ctx, c, "access assigned_report_comparison", entry.Encounter, ""); err != nil {
				return err
			}
			seen[entry.Encounter] = true
		}
		data := entry.Record.Result
		rev := strconv.Itoa(entry.Record.Revision)
		label := "Final"
		if data.Status == "C" {
			label = "Corrected"
		}
		row := clinical.ReportRow{ID: rev, Name: data.Label, Value: data.Value, Units: data.Unit, Subject: "self", Flag: data.Flag,
			ReferenceRange: data.Range, CollectionDate: data.Collected.Format(time.DateOnly),
			Locator: label + " · lab revision " + rev + " · sent " + data.Sent.Format(time.RFC3339)}
		values = append(values, object{"id": entry.Encounter + "/" + rev, "row": row, "source": entry.Encounter, "code": data.Code, "demo": true})
	}
	emit(w, 200, object{"rows": values, "aliases": clinical.ComparisonAliases()})
	return nil
}
