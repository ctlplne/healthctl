-- One owner-approved disclosure, never an assignment or a bearer credential.
CREATE TABLE emergency_access (
 id text PRIMARY KEY,
 visit_id text NOT NULL REFERENCES visits ON DELETE CASCADE,
 encounter_id text NOT NULL REFERENCES encounters ON DELETE CASCADE,
 revision bigint NOT NULL,
 recipient integer REFERENCES clinic_accounts ON DELETE SET NULL,
 issuer bytea REFERENCES sessions(digest) ON DELETE SET NULL,
 reason text NOT NULL CHECK(reason IN ('urgent_cover','unavailable_clinician')),
 created_at timestamptz NOT NULL DEFAULT now(),
 expires_at timestamptz NOT NULL DEFAULT now()+interval '15 minutes',
 read_at timestamptz,
 revoked_at timestamptz,
 reviewed_at timestamptz,
 decision text CHECK(decision IN ('accepted','escalated'))
);
CREATE INDEX emergency_recipient ON emergency_access(recipient,expires_at);
CREATE INDEX emergency_visit ON emergency_access(visit_id);
CREATE VIEW emergency_status AS
 SELECT g.*,CASE WHEN g.read_at IS NOT NULL THEN 'read'
 WHEN g.revoked_at IS NOT NULL OR g.recipient IS NULL OR s.digest IS NULL THEN 'closed'
 WHEN g.expires_at<=now() OR s.expires_at<=now() THEN 'expired'
 WHEN g.revision<>e.revision OR v.encounter_id IS DISTINCT FROM g.encounter_id
  OR v.clinician_id IS NULL OR v.clinician_id=g.recipient OR p.department<>account_department(g.recipient)
 THEN 'changed' ELSE 'available' END AS state
 FROM emergency_access g JOIN visits v ON v.id=g.visit_id AND v.owner_id=1
 JOIN patients p ON p.id=v.patient_id AND p.owner_id=1
 JOIN encounters e ON e.id=g.encounter_id AND e.owner_id=1
 LEFT JOIN sessions s ON s.digest=g.issuer AND s.owner_id=1 AND s.account_id IS NULL AND s.visit_id IS NULL;

CREATE FUNCTION end_emergency_access() RETURNS trigger
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
BEGIN
 IF TG_TABLE_NAME='visits' THEN
  UPDATE emergency_access SET revoked_at=now() WHERE visit_id=OLD.id AND read_at IS NULL AND revoked_at IS NULL;
 ELSE
  UPDATE emergency_access SET revoked_at=now() WHERE recipient=OLD.account AND read_at IS NULL AND revoked_at IS NULL;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER changed_emergency_visit AFTER UPDATE OF clinician_id ON visits
 FOR EACH ROW WHEN (NEW.clinician_id IS DISTINCT FROM OLD.clinician_id) EXECUTE FUNCTION end_emergency_access();
CREATE TRIGGER disabled_emergency_recipient AFTER UPDATE OF active ON org_identities
 FOR EACH ROW WHEN (OLD.active AND NOT NEW.active) EXECUTE FUNCTION end_emergency_access();
