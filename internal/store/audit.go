package store

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var ErrAudit = errors.New("audit chain or operator checkpoint does not match")

type AuditLine struct {
	Index    int64     `json:"index"`
	Time     time.Time `json:"at"`
	Category string    `json:"category"`
	Role     string    `json:"role"`
}
type AuditResult struct {
	Checkpoint string      `json:"checkpoint"`
	Count      int64       `json:"count"`
	More       bool        `json:"more"`
	Events     []AuditLine `json:"events,omitempty"`
}

func (s *Store) checkpoint(n int64, digest string) (string, error) {
	b, err := s.Digest([]any{"org-audit-v1", n, digest})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d.%x", n, b), nil
}

// VerifyAudit checks the entire chain and retained source rows against one
// consistent snapshot. Only allowlisted role/event metadata leaves the host.
// A checkpoint stored separately detects rollback up to that checkpoint.
func (s *Store) VerifyAudit(ctx context.Context, after int64, prior string) (AuditResult, error) {
	var out AuditResult
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	var head string
	if err = tx.QueryRowContext(ctx, "SELECT position,digest FROM audit_head WHERE singleton").Scan(&out.Count, &head); err != nil {
		return out, err
	}
	if after < 0 || after > out.Count {
		return out, ErrAudit
	}
	var check int64
	if prior != "" {
		n, _, ok := strings.Cut(prior, ".")
		check, err = strconv.ParseInt(n, 10, 64)
		if !ok || err != nil || check < 1 || check > out.Count {
			return out, ErrAudit
		}
	}
	var missing bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM audit_events a WHERE a.owner_id=1 AND NOT EXISTS
 (SELECT 1 FROM audit_chain c WHERE c.source_seq=a.seq AND NOT c.removed))`).Scan(&missing)
	if err != nil {
		return out, err
	}
	if missing {
		return out, ErrAudit
	}
	rows, err := tx.QueryContext(ctx, `SELECT c.position,c.source_seq,c.at_us,c.role_name,c.category,c.commitment,c.digest,c.removed,
 CASE WHEN c.removed THEN a.seq IS NULL AND original.position<c.position AND original.commitment=c.commitment
 WHEN d.position IS NOT NULL THEN a.seq IS NULL AND d.position>c.position
 ELSE a.seq IS NOT NULL AND c.commitment=audit_commitment(a) END IS TRUE
 FROM audit_chain c LEFT JOIN audit_events a ON a.seq=c.source_seq AND a.owner_id=1
 LEFT JOIN audit_chain d ON d.source_seq=c.source_seq AND d.removed
 LEFT JOIN audit_chain original ON original.source_seq=c.source_seq AND NOT original.removed ORDER BY c.position`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	previous := strings.Repeat("0", 64)
	var count int64
	for rows.Next() {
		var v AuditLine
		var seq, micros int64
		var digest, commitment string
		var removed, valid bool
		if err = rows.Scan(&v.Index, &seq, &micros, &v.Role, &v.Category, &commitment, &digest, &removed, &valid); err != nil {
			return out, err
		}
		count++
		b := sha256.Sum256([]byte(fmt.Sprintf("healthctl-audit-1|%s|%d|%d|%d|%s|%s|%s", previous, count, seq, micros, v.Role, v.Category, commitment)))
		if !valid || count != v.Index || removed != (v.Category == "source_removed") || hex.EncodeToString(b[:]) != digest {
			return out, ErrAudit
		}
		if check == count {
			expected, err := s.checkpoint(count, digest)
			if err != nil {
				return out, err
			}
			if !hmac.Equal([]byte(expected), []byte(prior)) {
				return out, ErrAudit
			}
		}
		previous = digest
		v.Time = time.UnixMicro(micros).UTC()
		if count > after && len(out.Events) < 1000 {
			out.Events = append(out.Events, v)
		}
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	if count != out.Count || previous != head {
		return out, ErrAudit
	}
	out.More = after+int64(len(out.Events)) < count
	out.Checkpoint, err = s.checkpoint(count, head)
	if err != nil {
		return out, err
	}
	return out, tx.Commit()
}
