package server

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Tickets coordinate human actions. A visit link or a receipt never conveys
// the authority to disclose, change or delete a record.
type serviceRequest struct {
	Receipt   string    `json:"receipt"`
	Category  string    `json:"category"`
	State     string    `json:"state"`
	Source    string    `json:"source"`
	Revision  int       `json:"revision"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func requestReceipt(c signedIn, category, nonce string) string {
	digest := sha256.Sum256([]byte("desk/v1/" + c.actor() + "/" + category + "/" + nonce))
	return hex.EncodeToString(digest[:12])
}

func requestCategory(category string) bool {
	switch category {
	case "access", "correction", "deletion", "consent", "incident":
		return true
	}
	return false
}

func requestTransition(category, state, next string) bool {
	if category == "incident" {
		return state == "received" && next == "contained" || state == "contained" && next == "reviewed" || state == "reviewed" && next == "closed"
	}
	return requestCategory(category) && (state == "received" && (next == "verified" || next == "declined") || state == "verified" && next == "reviewed" || state == "reviewed" && (next == "completed" || next == "declined"))
}

func serviceEvent(ctx context.Context, tx *sql.Tx, c signedIn, event, receipt string) error {
	// Do not duplicate the visit identifier into the ticket audit.
	_, err := tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,event,actor) VALUES(1,$1,$2)", "service_"+event+" "+receipt, c.Role)
	return err
}

var receiptPattern = regexp.MustCompile("^[0-9a-f]{24}$")
var mailboxPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}@[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?)+$`)

func (s *Server) submitRequest(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx, c := r.Context(), callerOf(r.Context())
	if owner != 1 || (c.Role != rolePatient && c.Role != roleOwner) || (c.Role == rolePatient && c.Visit == "") {
		return errForbidden
	}
	var in struct {
		Category string
		Receipt  string
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if !requestCategory(in.Category) || !receiptPattern.MatchString(in.Receipt) {
		return bad("Choose a request type and use a new reference.")
	}
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	source := "operator"
	if c.Role == rolePatient {
		source = "visit"
		var ok int
		if err = tx.QueryRowContext(ctx, "SELECT 1 FROM visits WHERE id=$1 AND owner_id=1 AND link_digest IS NOT NULL AND link_expires_at>now() FOR UPDATE", c.Visit).Scan(&ok); err != nil {
			if err == sql.ErrNoRows {
				return errForbidden
			}
			return err
		}
	}
	// The submitted nonce is scoped by the server to this actor and category.
	// Keep the reference stable on a lost acknowledgement even after closure.
	receipt := requestReceipt(c, in.Category, in.Receipt)
	result, err := tx.ExecContext(ctx, `INSERT INTO service_requests(receipt,owner_id,visit_id,source,category)
 VALUES($1,1,NULLIF($2,''),$3,$4) ON CONFLICT DO NOTHING`, receipt, c.Visit, source, in.Category)
	if err != nil {
		return err
	}
	added, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if added == 1 {
		if err = serviceEvent(ctx, tx, c, "received", receipt); err != nil {
			return err
		}
	}
	var state string
	err = tx.QueryRowContext(ctx, `SELECT receipt,state FROM service_requests WHERE owner_id=1 AND source=$1 AND category=$2
 AND (receipt=$4 OR (visit_id=NULLIF($3,'') AND state NOT IN ('completed','declined','closed')))
 ORDER BY receipt=$4 DESC LIMIT 1`, source, in.Category, c.Visit, receipt).Scan(&receipt, &state)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	emit(w, 200, object{"receipt": receipt, "state": state})
	return nil
}

func (s *Server) serviceDesk(w http.ResponseWriter, r *http.Request, owner int) error {
	ctx, c := r.Context(), callerOf(r.Context())
	if owner != 1 || c.Role != roleOwner {
		return errForbidden
	}
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	conflict := problem{409, "This request or contact changed. Reload the register before continuing."}
	if r.Method == "PUT" {
		var in struct {
			Mailbox  string
			Revision int
		}
		if err = decode(w, r, &in); err != nil {
			return err
		}
		if in.Revision < 0 || len(in.Mailbox) > 160 || (in.Mailbox != "" && (!mailboxPattern.MatchString(in.Mailbox) || strings.Contains(in.Mailbox, "..") || strings.Contains(in.Mailbox, ".@"))) {
			return bad("Use a public office email address or leave it blank.")
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO service_desk(owner_id,revision,mailbox) SELECT 1,1,$1 WHERE $2::integer=0 OR EXISTS(SELECT 1 FROM service_desk WHERE owner_id=1 AND revision=$2)
 ON CONFLICT(owner_id) DO UPDATE SET revision=service_desk.revision+1,mailbox=EXCLUDED.mailbox WHERE service_desk.revision=$2`, in.Mailbox, in.Revision)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return conflict
		}
		if err = serviceEvent(ctx, tx, c, "contact", ""); err != nil {
			return err
		}
	} else if r.Method == "POST" {
		var in struct {
			Receipt, Next string
			Revision      int
			Confirm       bool
		}
		if err = decode(w, r, &in); err != nil {
			return err
		}
		if !in.Confirm || !receiptPattern.MatchString(in.Receipt) || in.Revision < 1 {
			return bad("Verify the action outside this register before recording it.")
		}
		var state, category string
		if err = tx.QueryRowContext(ctx, "SELECT category,state FROM service_requests WHERE receipt=$1 AND owner_id=1 AND revision=$2 FOR UPDATE", in.Receipt, in.Revision).Scan(&category, &state); err != nil {
			if err == sql.ErrNoRows {
				return conflict
			}
			return err
		}
		if !requestTransition(category, state, in.Next) {
			return bad("Follow the review steps in order.")
		}
		if _, err = tx.ExecContext(ctx, `UPDATE service_requests SET state=$1,revision=revision+1,updated_at=now(),
   visit_id=CASE WHEN $1 IN ('completed','closed','declined') THEN NULL ELSE visit_id END WHERE receipt=$2`, in.Next, in.Receipt); err != nil {
			return err
		}
		if err = serviceEvent(ctx, tx, c, in.Next, in.Receipt); err != nil {
			return err
		}
	} else if err = serviceEvent(ctx, tx, c, "review", ""); err != nil {
		return err
	}
	var mailbox string
	var version int
	if err = tx.QueryRowContext(ctx, "SELECT revision,mailbox FROM service_desk WHERE owner_id=1").Scan(&version, &mailbox); err != nil && err != sql.ErrNoRows {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT receipt,category,state,source,revision,created_at,updated_at FROM service_requests WHERE owner_id=1 AND
 (state NOT IN ('completed','declined','closed') OR updated_at>=now()-interval '30 days') ORDER BY state IN ('completed','declined','closed'), created_at,receipt`)
	if err != nil {
		return err
	}
	defer rows.Close()
	requests := []serviceRequest{}
	for rows.Next() {
		var ticket serviceRequest
		if err = rows.Scan(&ticket.Receipt, &ticket.Category, &ticket.State, &ticket.Source, &ticket.Revision, &ticket.CreatedAt, &ticket.UpdatedAt); err != nil {
			return err
		}
		requests = append(requests, ticket)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	emit(w, 200, object{"mailbox": mailbox, "revision": version, "requests": requests})
	return nil
}
