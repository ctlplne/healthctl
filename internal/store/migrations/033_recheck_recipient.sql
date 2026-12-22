-- A private recheck is the default, including all earlier tasks. Only its
-- author can choose a successor at scheduling. An offer is not an assignment.
ALTER TABLE visit_documents ADD COLUMN recheck_recipient integer
 REFERENCES clinic_accounts(id) ON DELETE SET NULL;
ALTER TABLE visit_documents ADD CONSTRAINT named_recheck_recipient CHECK (
 recheck_recipient IS NULL OR (is_recheck AND previous_id IS NULL AND author<>recheck_recipient)
);
CREATE INDEX recheck_recipient_queue ON visit_documents(recheck_recipient,encounter_id)
 WHERE recheck_recipient IS NOT NULL;

-- An old grant must not revive if a practitioner is reinstated or a
-- registration is moved back. Preserve the original encrypted attribution.
CREATE FUNCTION clear_recheck_recipient() RETURNS trigger
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
BEGIN
 IF TG_TABLE_NAME='org_identities' THEN
  UPDATE visit_documents SET recheck_recipient=NULL WHERE recheck_recipient=OLD.account;
 ELSE
  UPDATE visit_documents d SET recheck_recipient=NULL
  FROM visits v WHERE v.encounter_id=d.encounter_id AND v.patient_id=OLD.id
   AND v.owner_id=OLD.owner_id AND d.recheck_recipient IS NOT NULL;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER recheck_identity_revoked AFTER UPDATE OF active,department,group_key ON org_identities
 FOR EACH ROW WHEN ((OLD.active AND NOT NEW.active) OR OLD.department<>NEW.department OR OLD.group_key<>NEW.group_key)
 EXECUTE FUNCTION clear_recheck_recipient();
CREATE TRIGGER recheck_registration_moved AFTER UPDATE OF department ON patients
 FOR EACH ROW WHEN (OLD.department<>NEW.department) EXECUTE FUNCTION clear_recheck_recipient();
