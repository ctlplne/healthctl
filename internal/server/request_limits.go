package server

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/ctlplne/healthctl/internal/store"
)

func (s *Server) requestLimit(w http.ResponseWriter, r *http.Request, owner int) error {
	c := callerOf(r.Context())
	if c.Role != roleOwner || owner != 1 || s.ReviewPending.Load() {
		return errForbidden
	}
	var in struct {
		Task     string `json:"task"`
		Confirm  bool   `json:"confirm"`
		Unset    bool   `json:"unset"`
		Limit    *int   `json:"limit"`
		Revision int64  `json:"revision"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	switch in.Task {
	case "interview", "assessment", "probe", "transcription":
	default:
		return bad("Choose an existing model task.")
	}
	if !in.Confirm || in.Revision < 1 || in.Unset != (in.Limit == nil) || in.Limit != nil && (*in.Limit < 0 || *in.Limit > 1000000000) {
		return bad("Confirm removal of the daily limit or enter a whole number from zero to one billion.")
	}
	digest := sha256.Sum256([]byte(c.raw))
	err := s.Store.SetRequestLimit(r.Context(), digest[:], recentAuth, in.Task, in.Revision, in.Limit)
	if errors.Is(err, store.ErrConflict) {
		return problem{409, "The request limit has changed. Recheck the installation and verify the server clock."}
	}
	if err != nil {
		return err
	}
	emit(w, 200, object{"ok": true})
	return nil
}

// taskObservations deliberately omits labels supplied by a remote provider,
// endpoint identifiers and clinical text. Activity is never a qualification.
type taskObservation struct {
	Purpose    string    `json:"purpose"`
	Task       string    `json:"task"`
	Operations int64     `json:"operations"`
	Requests   int64     `json:"requests"`
	Failures   int64     `json:"failures"`
	Retries    int64     `json:"retries"`
	Repairs    int64     `json:"repairs"`
	Incomplete int64     `json:"incomplete"`
	Price      *float64  `json:"pricedSubtotalUSD"`
	Median     int64     `json:"medianMs"`
	P95        int64     `json:"p95Ms"`
	Latest     time.Time `json:"latest"`
}

func taskObservations(ctx context.Context, tx *sql.Tx) ([]taskObservation, error) {
	rows, err := tx.QueryContext(ctx, `SELECT purpose,task,count(*),sum(requests),count(*) FILTER(WHERE status='failed'),
 sum(retries),sum(repairs),count(*) FILTER(WHERE estimated_usd IS NULL OR NOT usage_complete),sum(estimated_usd),
 percentile_disc(0.5) WITHIN GROUP(ORDER BY duration_ms),
 percentile_disc(0.95) WITHIN GROUP(ORDER BY duration_ms),max(occurred_at)
 FROM model_operations WHERE owner_id=1 AND occurred_at>=now()-interval '24 hours' GROUP BY purpose,task ORDER BY purpose,task`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []taskObservation{}
	for rows.Next() {
		var t taskObservation
		if err = rows.Scan(&t.Purpose, &t.Task, &t.Operations, &t.Requests, &t.Failures, &t.Retries, &t.Repairs, &t.Incomplete, &t.Price, &t.Median, &t.P95, &t.Latest); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
