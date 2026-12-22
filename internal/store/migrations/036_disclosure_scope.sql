-- Previous sessions cannot establish whether a change of profile has
-- happened since authorization. Expire only outstanding disclosures.
DELETE FROM consultation_briefs;
UPDATE emergency_access SET revoked_at=clock_timestamp()
 WHERE revoked_at IS NULL AND read_at IS NULL;

-- Never reinstate consent by switching back. A new disclosure identifier
-- also invalidates previews issued to the previous scope. This applies to
-- the session that changed, preserving independent users and completed reads.
CREATE FUNCTION end_scoped_disclosures() RETURNS trigger
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
BEGIN
 DELETE FROM consultation_briefs WHERE owner_ref=OLD.disclosure_ref OR visit_ref=OLD.disclosure_ref;
 UPDATE emergency_access SET revoked_at=clock_timestamp()
 WHERE issuer_ref=OLD.disclosure_ref AND revoked_at IS NULL AND read_at IS NULL;
 NEW.disclosure_ref := gen_random_uuid();
 RETURN NEW;
END $$;

CREATE TRIGGER session_scope_changed BEFORE UPDATE OF owner_id,account_id,visit_id ON sessions
 FOR EACH ROW WHEN (OLD.owner_id IS DISTINCT FROM NEW.owner_id
  OR OLD.account_id IS DISTINCT FROM NEW.account_id OR OLD.visit_id IS DISTINCT FROM NEW.visit_id)
 EXECUTE FUNCTION end_scoped_disclosures();
