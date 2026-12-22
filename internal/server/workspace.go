package server

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"net/http"
	"strings"
	"time"

	"github.com/ctlplne/healthctl/internal/clinical"
)

const evaluationID = 2

// The installation owner can create and administer an isolated rehearsal.
// A rehearsal session has no access to live settings, accounts or connectors.
func (s *Server) workspaceRoutes(m *http.ServeMux) {
	s.route(m, "POST /api/evaluation", true, s.sensitive(s.enterEvaluation))
	s.route(m, "GET /api/evaluation", true, s.evaluation)
	s.route(m, "PUT /api/evaluation", true, s.exercise)
	s.route(m, "DELETE /api/evaluation", true, s.sensitive(s.resetEvaluation))
}

func (s *Server) enterEvaluation(w http.ResponseWriter, r *http.Request, owner int) error {
	if owner != 1 {
		return errForbidden
	}
	ctx := r.Context()
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `INSERT INTO owners(id,username,password_hash,provider)
 VALUES(2,$1,'','{"kind":"demo","model":"synthetic","endpoint":"","structured":"auto"}') ON CONFLICT (id) DO NOTHING`, "evaluation-"+token(16)); err != nil {
		return err
	}
	old := sha256.Sum256([]byte(callerOf(ctx).raw))
	var auth time.Time
	if err = tx.QueryRowContext(ctx, "DELETE FROM sessions WHERE digest=$1 AND owner_id=1 RETURNING authenticated_at", old[:]).Scan(&auth); err != nil {
		return err
	}
	raw := token(32)
	digest := sha256.Sum256([]byte(raw))
	if _, err = tx.ExecContext(ctx, "INSERT INTO sessions(digest,owner_id,expires_at,authenticated_at) VALUES($1,2,now()+interval '12 hours',$2)", digest[:], auth); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,event) VALUES(1,'entered_evaluation')"); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.setCookie(w, raw, int(SessionLife.Seconds()))
	s.emitSession(w, false, evaluationID, raw)
	return nil
}

func (s *Server) evaluation(w http.ResponseWriter, r *http.Request, owner int) error {
	if owner != evaluationID {
		return errForbidden
	}
	ctx := r.Context()
	// Keep exercise settings and visit counts together while other devices
	// may be finishing a visit or the administrator may be resetting it.
	tx, err := s.Store.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var start, generated time.Time
	if err := tx.QueryRowContext(ctx, "SELECT created_at, now() FROM owners WHERE id=$1 FOR SHARE", owner).Scan(&start, &generated); err != nil {
		return err
	}
	var visits, started, confirmed int
	var seconds float64
	err = s.Store.WalkVisitHistories(ctx, tx, owner, func(opened time.Time, e *clinical.Encounter) error {
		visits++
		if e == nil {
			return nil
		}
		if !e.Demo {
			return errForbidden
		}
		started++
		if visitStatus(e) == "confirmed" {
			confirmed++
			seconds += e.UpdatedAt.Sub(opened).Seconds()
		}
		return nil
	})
	if err != nil {
		return err
	}
	out := object{"format": "healthctl/rehearsal-1", "simulation": true, "model": "deterministic fixture", "startedAt": start, "generatedAt": generated.UTC(), "visits": visits, "started": started, "confirmed": confirmed, "remoteCalls": 0, "modelCostUSD": 0, "notice": clinical.Notice}
	if confirmed > 0 {
		out["meanSecondsToLastConfirmedUpdate"] = seconds / float64(confirmed)
	}
	if err = s.exerciseReport(r, tx, out, seconds/float64(max(confirmed, 1)), confirmed); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,event,actor) VALUES($1,'evaluation_report',$2)", owner, callerOf(ctx).actor()); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	emit(w, 200, out)
	return nil
}

func (s *Server) resetEvaluation(w http.ResponseWriter, r *http.Request, owner int) error {
	if owner != evaluationID {
		return errForbidden
	}
	var in struct{ Confirm string }
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if in.Confirm != "RESET" {
		return bad("Type RESET to erase the fictional clinic.")
	}
	ctx := r.Context()
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Scope rows own every rehearsal session and account. Records have a
	// restrictive parent FK so remove those under the same lock first.
	var id int
	if err = tx.QueryRowContext(ctx, "SELECT id FROM owners WHERE id=2 FOR UPDATE").Scan(&id); err != nil {
		return err
	}
	for _, q := range []string{"DELETE FROM encounters WHERE owner_id=2", "DELETE FROM audit_events WHERE owner_id=2", "DELETE FROM owners WHERE id=2", "INSERT INTO audit_events(owner_id,event) VALUES(1,'evaluation_reset')"} {
		if _, err = tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.setCookie(w, "", -1)
	s.emitSession(w, false, 0, "")
	return nil
}

func (s *Server) ownerPermission(r *http.Request, pattern string, c signedIn) error {
	if c.Owner >= 3 {
		// A profile is reachable only through an authenticated owner switch.
		path := pattern[strings.IndexByte(pattern, ' ')+1:]
		if strings.HasPrefix(path, "/api/clinic/") || strings.HasPrefix(path, "/api/visit") || strings.HasPrefix(path, "/api/installation/") || path == "/api/evaluation" {
			return errForbidden
		}
	}
	if c.Owner == evaluationID {
		if strings.HasPrefix(pattern[strings.IndexByte(pattern, ' ')+1:], "/api/clinic/") {
			return nil
		}
		switch pattern {
		case "GET /api/evaluation", "PUT /api/evaluation", "DELETE /api/evaluation", "POST /api/logout", "POST /api/reauth":
			return nil
		}
		return errForbidden
	}
	if strings.Contains(pattern, "/api/encounters/{id}") {
		visit, _, err := s.Store.VisitForEncounter(r.Context(), c.Owner, r.PathValue("id"))
		if err != nil {
			return err
		}
		if visit != "" {
			return sql.ErrNoRows
		}
	}
	return nil
}

func (s *Server) assigned(ctx context.Context, c signedIn, id string) error {
	var ok bool
	err := s.Store.DB.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM visits WHERE id=$1 AND owner_id=$2 AND clinician_id=$3)", id, c.Owner, c.Account).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Server) roster(w http.ResponseWriter, r *http.Request, owner int) error {
	c := callerOf(r.Context())
	rows, err := s.Store.DB.QueryContext(r.Context(), "SELECT id,display_name,account_department(id) FROM clinic_accounts WHERE owner_id=$1 AND role='clinician' AND assignable_account(clinic_accounts.id,$2) AND ($3 OR account_department(id)=$4) ORDER BY display_name,id", owner, s.Identity != nil, c.Role == roleOwner, c.Department)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []object{}
	for rows.Next() {
		var id int
		var name, department string
		if err := rows.Scan(&id, &name, &department); err != nil {
			return err
		}
		out = append(out, object{"id": id, "name": name, "department": department})
	}
	if err = rows.Err(); err != nil {
		return err
	}
	emit(w, 200, object{"clinicians": out})
	return nil
}
