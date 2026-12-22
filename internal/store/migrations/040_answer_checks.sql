-- One in-app question about an already visible answer. Store only references,
-- keyed comparisons and a timestamp. No clinical text, link or note.
CREATE TABLE visit_answer_checks (
 visit_id text PRIMARY KEY REFERENCES visits(id) ON DELETE CASCADE,
 encounter_id text NOT NULL UNIQUE REFERENCES encounters(id) ON DELETE CASCADE,
 clinician_id integer NOT NULL REFERENCES clinic_accounts(id) ON DELETE CASCADE,
 revision bigint NOT NULL,
 value_hash bytea NOT NULL CHECK (length(value_hash)=32),
 receipt_hash bytea NOT NULL CHECK (length(receipt_hash)=32),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

CREATE FUNCTION retire_answer_check() RETURNS trigger
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
BEGIN
 IF TG_TABLE_NAME='visits' THEN
  DELETE FROM visit_answer_checks WHERE visit_id=OLD.id;
 ELSIF TG_TABLE_NAME='encounters' THEN
  DELETE FROM visit_answer_checks WHERE encounter_id=OLD.id;
 ELSIF TG_TABLE_NAME='org_identities' THEN
  DELETE FROM visit_answer_checks WHERE clinician_id=OLD.account;
 ELSIF TG_TABLE_NAME='patients' THEN
  DELETE FROM visit_answer_checks WHERE visit_id IN (SELECT id FROM visits WHERE patient_id=OLD.id);
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER retire_check_assignment AFTER UPDATE OF clinician_id,observer_id,patient_id,
 encounter_id,link_digest,link_expires_at,consent_at,consent_version,assignment_version ON visits
 FOR EACH ROW EXECUTE FUNCTION retire_answer_check();
CREATE TRIGGER retire_check_revision AFTER UPDATE OF revision ON encounters
 FOR EACH ROW WHEN (OLD.revision<>NEW.revision) EXECUTE FUNCTION retire_answer_check();
CREATE TRIGGER retire_check_department AFTER UPDATE OF department ON patients
 FOR EACH ROW WHEN (OLD.department<>NEW.department) EXECUTE FUNCTION retire_answer_check();
CREATE TRIGGER retire_check_directory AFTER UPDATE OF active,department,group_key ON org_identities
 FOR EACH ROW WHEN (OLD.active<>NEW.active OR OLD.department<>NEW.department OR OLD.group_key<>NEW.group_key)
 EXECUTE FUNCTION retire_answer_check();
CREATE INDEX answer_check_recipient ON visit_answer_checks(clinician_id);
