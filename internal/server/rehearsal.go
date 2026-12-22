package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"
)

type exercise struct {
	Revision   int        `json:"revision"`
	Department string     `json:"department"`
	Usual      int        `json:"usualSeconds"`
	Missing    []string   `json:"missing"`
	Assisted   bool       `json:"assisted"`
	Started    time.Time  `json:"startedAt"`
	Ended      *time.Time `json:"endedAt,omitempty"`
	Duration   int64      `json:"elapsedSeconds"`
}

func (s *Server) exercise(w http.ResponseWriter, r *http.Request, owner int) error {
	if owner != evaluationID || callerOf(r.Context()).Role != roleOwner {
		return errForbidden
	}
	var in struct {
		Revision         int
		Department       string
		UsualSeconds     int
		Missing          []string
		Assisted, Finish bool
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if in.Revision < 0 || in.UsualSeconds < 0 || in.UsualSeconds > 86400 || !slices.Contains([]string{"general", "respiratory", "metabolic"}, in.Department) {
		return bad("Choose a sample exercise and check the usual duration.")
	}
	seen := map[string]bool{}
	for _, v := range in.Missing {
		if seen[v] || !slices.Contains([]string{"setup", "role", "link", "language", "report", "review", "evidence", "integration", "recovery", "accessibility"}, v) {
			return bad("Choose a listed gap once.")
		}
		seen[v] = true
	}
	if in.Missing == nil {
		in.Missing = []string{}
	}
	raw, err := json.Marshal(in.Missing)
	if err != nil {
		return err
	}
	ctx := r.Context()
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var changed sql.Result
	if in.Revision == 0 && !in.Finish {
		changed, err = tx.ExecContext(ctx, `INSERT INTO rehearsal_exercise(owner_id,revision,department,usual_seconds,missing,assisted)
    VALUES(2,1,$1,$2,$3,$4) ON CONFLICT DO NOTHING`, in.Department, in.UsualSeconds, raw, in.Assisted)
	} else {
		changed, err = tx.ExecContext(ctx, `UPDATE rehearsal_exercise SET revision=revision+1,usual_seconds=$1,missing=$2,assisted=assisted OR $3,
    ended_at=CASE WHEN $4 THEN now() END WHERE owner_id=2 AND revision=$5 AND department=$6 AND ended_at IS NULL`, in.UsualSeconds, raw, in.Assisted, in.Finish, in.Revision, in.Department)
	}
	if err != nil {
		return err
	}
	n, err := changed.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return problem{409, "This exercise changed or has finished. Review the latest results before continuing."}
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,event) VALUES(2,'exercise_updated')"); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return s.evaluation(w, r, owner)
}

func (s *Server) exerciseReport(r *http.Request, tx *sql.Tx, out object, mean float64, confirmed int) error {
	var e exercise
	var missing []byte
	err := tx.QueryRowContext(r.Context(), `SELECT revision,department,usual_seconds,missing,assisted,started_at,ended_at,
  GREATEST(0,floor(extract(epoch FROM coalesce(ended_at,now())-started_at)))::bigint
  FROM rehearsal_exercise WHERE owner_id=2`).Scan(&e.Revision, &e.Department, &e.Usual, &missing, &e.Assisted, &e.Started, &e.Ended, &e.Duration)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err = json.Unmarshal(missing, &e.Missing); err != nil {
		return err
	}
	out["exercise"] = e
	if confirmed > 0 && e.Usual > 0 {
		out["differenceSecondsPerConfirmedVisit"] = mean - float64(e.Usual)
	}
	out["limits"] = "Fictional practice only. Elapsed time includes waits. Visit totals cover the entire rehearsal workspace. Usual time is operator supplied. No independent usability, clinical or cost conclusions."
	return nil
}
