-- No legacy personal record is linked. These short-lived permissions carry
-- no names, visit text, model input, attachments or plaintext references.
CREATE TABLE consultation_briefs (
 visit_id text PRIMARY KEY REFERENCES visits(id) ON DELETE CASCADE,
 target_id text NOT NULL UNIQUE REFERENCES encounters(id) ON DELETE CASCADE,
 target_revision bigint NOT NULL,
 recipient integer NOT NULL REFERENCES clinic_accounts(id) ON DELETE CASCADE,
 code_digest bytea UNIQUE,
 expires_at timestamptz NOT NULL,
 source_id text UNIQUE REFERENCES encounters(id) ON DELETE CASCADE,
 source_revision bigint,
 -- Use revocable, non-authenticating identifiers. The backup excludes
 -- transient grants as well as sessions. Plain database restores purge both.
 visit_ref uuid NOT NULL REFERENCES sessions(disclosure_ref) ON DELETE CASCADE,
 owner_ref uuid REFERENCES sessions(disclosure_ref) ON DELETE CASCADE,
 approved_at timestamptz,
 projection_digest bytea,
 CHECK (source_id IS DISTINCT FROM target_id),
 CHECK ((source_id IS NULL AND code_digest IS NOT NULL AND source_revision IS NULL AND approved_at IS NULL AND owner_ref IS NULL AND projection_digest IS NULL)
 OR (source_id IS NOT NULL AND code_digest IS NULL AND source_revision IS NOT NULL AND approved_at IS NOT NULL AND owner_ref IS NOT NULL AND projection_digest IS NOT NULL))
);
CREATE INDEX consultation_brief_expiry ON consultation_briefs(expires_at);

-- Clear the grant on the first change, even if the assignment is later
-- restored. These triggers use the migration's installation search path.
CREATE FUNCTION close_consultation_brief() RETURNS trigger
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
BEGIN
 IF TG_TABLE_NAME='encounters' THEN
  DELETE FROM consultation_briefs WHERE source_id=OLD.id OR target_id=OLD.id;
 ELSIF TG_TABLE_NAME='visits' THEN
  DELETE FROM consultation_briefs WHERE visit_id=OLD.id;
 ELSIF TG_TABLE_NAME='org_identities' THEN
  DELETE FROM consultation_briefs WHERE recipient=OLD.account;
 ELSIF TG_TABLE_NAME='patients' THEN
  DELETE FROM consultation_briefs WHERE visit_id IN (SELECT id FROM visits WHERE patient_id=OLD.id);
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER close_brief_revision AFTER UPDATE OF revision ON encounters
 FOR EACH ROW WHEN (OLD.revision<>NEW.revision) EXECUTE FUNCTION close_consultation_brief();
CREATE TRIGGER close_brief_assignment AFTER UPDATE OF clinician_id,link_digest,patient_id,encounter_id,consent_version,consent_at,link_expires_at ON visits
 FOR EACH ROW WHEN (OLD.clinician_id IS DISTINCT FROM NEW.clinician_id OR OLD.link_digest IS DISTINCT FROM NEW.link_digest
  OR OLD.consent_version IS DISTINCT FROM NEW.consent_version OR OLD.consent_at IS DISTINCT FROM NEW.consent_at
  OR OLD.link_expires_at IS DISTINCT FROM NEW.link_expires_at
  OR OLD.patient_id IS DISTINCT FROM NEW.patient_id OR OLD.encounter_id IS DISTINCT FROM NEW.encounter_id)
 EXECUTE FUNCTION close_consultation_brief();
CREATE TRIGGER close_brief_directory AFTER UPDATE OF active,department,group_key ON org_identities
 FOR EACH ROW WHEN ((OLD.active AND NOT NEW.active) OR OLD.department<>NEW.department OR OLD.group_key<>NEW.group_key)
 EXECUTE FUNCTION close_consultation_brief();
CREATE TRIGGER close_brief_registration AFTER UPDATE OF department ON patients
 FOR EACH ROW WHEN (OLD.department<>NEW.department) EXECUTE FUNCTION close_consultation_brief();
CREATE INDEX consultation_brief_owner_session ON consultation_briefs(owner_ref);
CREATE INDEX consultation_brief_visit_session ON consultation_briefs(visit_ref);
