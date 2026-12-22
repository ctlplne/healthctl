package server

import (
	"github.com/ctlplne/healthctl/internal/medicines"
	"net/http"
)

func (s *Server) medicineSearch(w http.ResponseWriter, r *http.Request, _ int) error {
	var in struct{ Name string }
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if len(in.Name) > 200 {
		return bad("Keep the product name under 200 bytes.")
	}
	emit(w, 200, object{"matches": medicines.Fixture.Match(in.Name), "synthetic": true})
	return nil
}

func (s *Server) medicineChecks(w http.ResponseWriter, r *http.Request, owner int) error {
	if callerOf(r.Context()).Role != roleClinician {
		return errForbidden
	}
	e, err := s.Store.Get(r.Context(), owner, r.PathValue("id"))
	if err != nil {
		return err
	}
	emit(w, 200, object{"revision": e.Revision, "confirmed": e.ConfirmedRevision, "checks": e.PrivateChecks})
	return nil
}
