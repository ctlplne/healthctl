package server

import (
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode"
)

const userSchema = "urn:ietf:params:scim:schemas:core:2.0:User"

type scimUser struct {
	Schemas    []string `json:"schemas"`
	ID         string   `json:"id,omitempty"`
	ExternalID string   `json:"externalId,omitempty"`
	Username   string   `json:"userName"`
	Name       string   `json:"displayName"`
	Active     *bool    `json:"active"`
	Roles      []struct {
		Value string `json:"value"`
	} `json:"roles"`
}

func (s *Server) scimRoutes(m *http.ServeMux) {
	for _, pattern := range []string{"POST /scim/v2/Users", "GET /scim/v2/Users/{id}", "PUT /scim/v2/Users/{id}", "DELETE /scim/v2/Users/{id}"} {
		m.HandleFunc(pattern, s.scim)
	}
}

func (s *Server) scim(w http.ResponseWriter, r *http.Request) {
	ctx, id := r.Context(), s.Identity
	write := func(code int, out any) {
		w.Header().Set("Content-Type", "application/scim+json")
		w.WriteHeader(code)
		if out != nil {
			json.NewEncoder(w).Encode(out)
		}
	}
	fail := func(code int) {
		write(code, object{"schemas": []string{"urn:ietf:params:scim:api:messages:2.0:Error"}, "status": strconv.Itoa(code), "detail": "Check the directory connection, account and group mapping."})
	}
	want := sha256.Sum256([]byte("Bearer " + id.cfg.SCIMToken))
	got := sha256.Sum256([]byte(r.Header.Get("Authorization")))
	if !strings.EqualFold(r.Host, id.host) || r.Header.Get("Cookie") != "" || r.Header.Get("Origin") != "" || subtle.ConstantTimeCompare(want[:], got[:]) != 1 {
		fail(401)
		return
	}
	var u scimUser
	var subject []byte
	if r.Method == "POST" || r.Method == "PUT" {
		content := strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0])
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		d.DisallowUnknownFields()
		if (content != "application/scim+json" && content != "application/json") || d.Decode(&u) != nil || d.Decode(&struct{}{}) != io.EOF || len(u.Schemas) != 1 || u.Schemas[0] != userSchema || len(u.Roles) != 1 || u.Active == nil || u.ID != "" && u.ID != r.PathValue("id") {
			fail(400)
			return
		}
		for _, x := range []string{u.ExternalID, u.Username, u.Name} {
			if x == "" || strings.TrimSpace(x) != x || strings.IndexFunc(x, unicode.IsControl) >= 0 {
				fail(400)
				return
			}
		}
		if len(u.ExternalID) > 255 || len(u.Username) > 80 || len(u.Name) > 80 || id.cfg.Groups[u.Roles[0].Value].Role == "" {
			fail(400)
			return
		}
		var err error
		subject, err = s.subjectKey(u.ExternalID)
		if err != nil {
			fail(500)
			return
		}
	}
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		fail(500)
		return
	}
	defer tx.Rollback()
	var account int
	var role, group string
	if r.Method == "POST" {
		group = u.Roles[0].Value
		scope := id.cfg.Groups[group]
		err = tx.QueryRowContext(ctx, `INSERT INTO clinic_accounts(owner_id,username,password_hash,role,display_name)
   SELECT 1,$1,''::bytea,$2,$3 WHERE EXISTS(SELECT 1 FROM owners WHERE id=1 AND username<>$1)
   ON CONFLICT DO NOTHING RETURNING id`, u.Username, scope.Role, u.Name).Scan(&account)
		if err == nil {
			err = tx.QueryRowContext(ctx, `INSERT INTO org_identities(account,subject_key,group_key,department,active)
     VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING RETURNING account`, account, subject, group, scope.Department, *u.Active).Scan(&account)
		}
		if errors.Is(err, sql.ErrNoRows) {
			fail(409)
			return
		}
		if err != nil {
			fail(500)
			return
		}
	} else {
		account, err = strconv.Atoi(r.PathValue("id"))
		if err != nil || account <= 0 {
			fail(404)
			return
		}
		var name, username string
		var active bool
		var key []byte
		err = tx.QueryRowContext(ctx, `SELECT a.username,a.display_name,a.role,i.subject_key,i.group_key,i.active
    FROM clinic_accounts a JOIN org_identities i ON a.id=i.account WHERE a.id=$1 AND a.owner_id=1 FOR UPDATE`, account).Scan(&username, &name, &role, &key, &group, &active)
		if errors.Is(err, sql.ErrNoRows) {
			fail(404)
			return
		}
		if err != nil {
			fail(500)
			return
		}
		switch r.Method {
		case "GET", "HEAD":
			u = scimUser{Schemas: []string{userSchema}, Username: username, Name: name, Active: &active, Roles: []struct {
				Value string `json:"value"`
			}{{group}}}
		case "PUT":
			// A role or subject change requires explicit reprovisioning so that
			// unrelated permissions and old visit assignments cannot be inherited.
			if group != u.Roles[0].Value || username != u.Username || subtle.ConstantTimeCompare(subject, key) != 1 {
				fail(409)
				return
			}
			if _, err = tx.ExecContext(ctx, "UPDATE org_identities SET active=$1 WHERE account=$2", *u.Active, account); err == nil {
				_, err = tx.ExecContext(ctx, "UPDATE clinic_accounts SET display_name=$1 WHERE id=$2", u.Name, account)
			}
			if err == nil {
				_, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE account_id=$1", account)
			}
			if err == nil && !*u.Active {
				_, err = tx.ExecContext(ctx, `UPDATE visits SET clinician_id=CASE WHEN clinician_id=$1 THEN NULL ELSE clinician_id END,observer_id=CASE WHEN observer_id=$1 THEN NULL ELSE observer_id END WHERE owner_id=1 AND (clinician_id=$1 OR observer_id=$1)`, account)
			}
		case "DELETE":
			_, err = tx.ExecContext(ctx, "DELETE FROM clinic_accounts WHERE owner_id=1 AND id=$1", account)
		}
		if err != nil {
			fail(500)
			return
		}
	}
	event := "directory_" + r.Method
	if r.Method == "DELETE" || r.Method == "PUT" && !*u.Active {
		event = "identity_revoked"
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(owner_id,actor,event) VALUES(1,'directory',$1)", event+" "+strconv.Itoa(account)); err != nil {
		fail(500)
		return
	}
	if tx.Commit() != nil {
		fail(500)
		return
	}
	if r.Method == "DELETE" {
		write(204, nil)
		return
	}
	u.ID, u.ExternalID = strconv.Itoa(account), ""
	if r.Method == "POST" {
		w.Header().Set("Location", s.PublicOrigin+"/scim/v2/Users/"+u.ID)
		write(201, u)
		return
	}
	write(200, u)
}
