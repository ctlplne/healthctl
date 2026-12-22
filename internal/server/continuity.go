package server

import (
	"net/http"
	"strconv"
	"time"
)

// A departure review is advisory. There is no prerequisite to suspending a
// sign-in. Keep even the counts away from the roster and visit responses.
type departureImpact struct {
	AsOf             time.Time `json:"asOf"`
	Visits           int       `json:"visits"`
	Authored         int       `json:"authored"`
	WithoutRecipient int       `json:"withoutRecipient"`
	Incoming         int       `json:"incoming"`
}

func (s *Server) departure(w http.ResponseWriter, r *http.Request, owner int) error {
	c := callerOf(r.Context())
	if c.Role != roleOwner || c.Owner != owner || (owner != 1 && owner != evaluationID) {
		return errForbidden
	}
	account, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || account < 1 {
		return bad("Choose a clinician account.")
	}
	var out departureImpact
	// One snapshot, no dossier fields, no decryption. A nomination alone
	// never means the visit has been assigned or a handoff accepted.
	err = s.Store.DB.QueryRowContext(r.Context(), `SELECT statement_timestamp(),
          (SELECT count(*) FROM visits WHERE owner_id=$1 AND clinician_id=$2),
          totals.authored, totals.unassigned, totals.incoming
        FROM clinic_accounts c CROSS JOIN (
          SELECT count(*) FILTER (WHERE d.author=$2) AS authored,
            count(*) FILTER (WHERE d.author=$2 AND NOT COALESCE(
                a.role='clinician' AND assignable_account(a.id,$3)
                AND account_department(a.id)=p.department,false)) AS unassigned,
            count(*) FILTER (WHERE d.recheck_recipient=$2) AS incoming
          FROM visit_documents d
          JOIN visits v ON v.encounter_id=d.encounter_id AND v.owner_id=$1
          JOIN patients p ON p.id=v.patient_id AND p.owner_id=$1
          JOIN encounters e ON e.id=v.encounter_id AND e.owner_id=$1
          LEFT JOIN clinic_accounts a ON a.owner_id=$1 AND a.id=d.recheck_recipient
          WHERE d.is_recheck AND d.previous_id IS NULL
            AND (d.author=$2 OR d.recheck_recipient=$2)
            AND NOT EXISTS (SELECT FROM visit_documents n WHERE n.previous_id=d.id)
        ) totals WHERE c.owner_id=$1 AND c.id=$2 AND c.role='clinician'`,
		owner, account, s.Identity != nil).Scan(&out.AsOf, &out.Visits, &out.Authored, &out.WithoutRecipient, &out.Incoming)
	if err != nil {
		return err
	}
	if err := s.audit(r.Context(), c, "access departure_review clinician:"+strconv.Itoa(account), "", ""); err != nil {
		return err
	}
	emit(w, 200, out)
	return nil
}
