-- The creator may no longer be the person who issued the current link.
-- Historical issue events and link changes were separate commits and
-- cannot establish this reliably. Expire old grants on upgrade, retaining
-- every visit and saved answer. A current registrar can reissue a link.
ALTER TABLE visits ADD COLUMN link_issuer integer REFERENCES clinic_accounts(id);
CREATE INDEX visits_link_issuer ON visits(link_issuer) WHERE link_issuer IS NOT NULL;

CREATE FUNCTION end_visit_sessions() RETURNS trigger
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
BEGIN
 UPDATE model_jobs SET status='superseded',lease_until=NULL,finished_at=now(),visit_session=NULL
 WHERE owner_id=OLD.owner_id AND encounter_id=OLD.encounter_id AND status IN ('running','queued')
 AND visit_session IN (SELECT digest FROM sessions WHERE visit_id=OLD.id);
 DELETE FROM sessions WHERE visit_id=OLD.id;
 RETURN NEW;
END $$;
CREATE TRIGGER visit_link_changed AFTER UPDATE OF link_digest ON visits
 FOR EACH ROW WHEN (OLD.link_digest IS DISTINCT FROM NEW.link_digest)
 EXECUTE FUNCTION end_visit_sessions();

WITH closed AS (
 UPDATE visits SET link_digest=NULL,link_expires_at=NULL WHERE link_digest IS NOT NULL
 RETURNING owner_id,id
)
INSERT INTO audit_events(owner_id,actor,event)
 SELECT owner_id,'system','visit_revoked '||id FROM closed;

CREATE FUNCTION revoke_issuer_links() RETURNS trigger
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
DECLARE issuer integer;
BEGIN
 IF TG_OP='DELETE' THEN issuer:=OLD.id; ELSE issuer:=OLD.account; END IF;
 WITH closed AS (
  UPDATE visits SET link_digest=NULL,link_expires_at=NULL,link_issuer=NULL WHERE link_issuer=issuer
  RETURNING owner_id,id
 )
 INSERT INTO audit_events(owner_id,actor,event)
 SELECT owner_id,'system','visit_revoked '||id FROM closed;
 IF TG_OP='DELETE' THEN RETURN OLD; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER removed_link_issuer BEFORE DELETE ON clinic_accounts
 FOR EACH ROW EXECUTE FUNCTION revoke_issuer_links();
CREATE TRIGGER disabled_link_issuer BEFORE UPDATE OF active ON org_identities
 FOR EACH ROW WHEN (OLD.active AND NOT NEW.active) EXECUTE FUNCTION revoke_issuer_links();
