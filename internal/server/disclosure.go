package server

import (
	"context"
	"github.com/ctlplne/healthctl/internal/privacy"
	"net/http"
)

func (s *Server) registeredMask(ctx context.Context, owner int, patient string) (privacy.Masker, error) {
	if owner >= 3 {
		profile, err := s.Store.Household(ctx, owner)
		if err != nil {
			return privacy.Masker{}, err
		}
		return privacy.New(profile.Label, profile.Carer), nil
	}
	if patient == "" {
		return privacy.Masker{}, nil
	}
	p, err := s.Store.Patient(ctx, owner, patient)
	if err != nil {
		return privacy.Masker{}, err
	}
	return privacy.New(p.Name, p.RecordNumber, p.ABHA), nil
}
func (s *Server) encounterMask(ctx context.Context, owner int, id string) (privacy.Masker, error) {
	_, patient, err := s.Store.VisitForEncounter(ctx, owner, id)
	if err != nil {
		return privacy.Masker{}, err
	}
	return s.registeredMask(ctx, owner, patient)
}

// Only preview the signed-in user's own supplied text. Never return
// registrations, matching substrings or offsets.
func (s *Server) previewDisclosure(w http.ResponseWriter, r *http.Request, owner int) error {
	var in struct{ Text string }
	if err := decode(w, r, &in); err != nil {
		return err
	}
	var patient string
	ctx := r.Context()
	if c := callerOf(ctx); c.Role == rolePatient {
		v, err := s.Store.Visit(ctx, owner, c.Visit)
		if err != nil {
			return err
		}
		patient = v.PatientID
	}
	mask, err := s.registeredMask(ctx, owner, patient)
	if err != nil {
		return err
	}
	safe, hits := mask.Text(in.Text)
	emit(w, 200, object{"text": safe, "version": privacy.Version, "count": len(hits)})
	return nil
}
