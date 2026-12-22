-- Only the primary installation has an organization audit trail. Do not
-- preserve evaluation or household records past an explicit reset/deletion.
CREATE TABLE audit_head (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    position bigint NOT NULL,
    digest text NOT NULL
);
INSERT INTO audit_head(position,digest) VALUES (0,repeat('0',64));
CREATE TABLE audit_chain (
    position bigint PRIMARY KEY,
    source_seq bigint NOT NULL,
    removed boolean NOT NULL,
    at_us bigint NOT NULL,
    category text NOT NULL,
    role_name text NOT NULL,
    commitment text NOT NULL,
    digest text NOT NULL,
    UNIQUE(source_seq,removed)
);

CREATE FUNCTION audit_commitment(e audit_events) RETURNS text
LANGUAGE sql STABLE AS $$
 SELECT encode(sha256(convert_to(jsonb_build_array(e.seq,
  (extract(epoch FROM e.occurred_at)*1000000)::bigint,e.owner_id,e.actor,
  e.encounter_id,e.patient_id,e.event,e.settings_change)::text,'UTF8')),'hex')
$$;

CREATE FUNCTION audit_append(e audit_events, gone boolean) RETURNS void
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
DECLARE
 pos bigint;
 prior text;
 actor_role text := split_part(e.actor,':',1);
 kind text := split_part(e.event,' ',1);
 at_us bigint := (extract(epoch FROM e.occurred_at)*1000000)::bigint;
 fingerprint text := audit_commitment(e);
 next_hash text;
BEGIN
 IF e.owner_id <> 1 THEN RETURN; END IF;
 IF actor_role NOT IN ('owner','staff','clinician','vitals','patient') THEN actor_role := 'system'; END IF;
 IF kind NOT IN ('signed_in','access','account_created','account_removed',
  'patient_created','patient_deleted','visit_link_issued','visit_opened','visit_history_started',
  'visit_revoked','provider_selected','download','draft_created','draft_edited','document_approved',
  'document_print_authorized','document_copy_authorized','measurement_export','test_lab_accepted',
  'observer_assigned','arithmetic_exercise','encounter_deleted','entered_evaluation','evaluation_reset',
  'audit_export','audit_verified','oidc_login','identity_revoked','retention_changed','maintenance_started',
  'maintenance_ended') THEN kind := 'other'; END IF;
 IF gone THEN
  kind := 'source_removed';
  at_us := (extract(epoch FROM clock_timestamp())*1000000)::bigint;
 END IF;
 SELECT position+1,digest INTO STRICT pos,prior FROM audit_head WHERE singleton FOR UPDATE;
 next_hash := encode(sha256(convert_to(concat_ws('|','healthctl-audit-1',prior,pos,e.seq,at_us,actor_role,kind,fingerprint),'UTF8')),'hex');
 INSERT INTO audit_chain(position,source_seq,removed,at_us,role_name,category,commitment,digest)
 VALUES(pos,e.seq,gone,at_us,actor_role,kind,fingerprint,next_hash);
 UPDATE audit_head SET position=pos,digest=next_hash WHERE singleton;
END $$;

CREATE FUNCTION audit_capture() RETURNS trigger LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
BEGIN
 IF TG_OP='UPDATE' THEN RAISE EXCEPTION 'audit history cannot be edited'; END IF;
 IF TG_OP='DELETE' AND OLD.owner_id=1 AND
    (OLD.encounter_id IS NULL OR EXISTS(SELECT 1 FROM encounters WHERE id=OLD.encounter_id)) THEN
  RAISE EXCEPTION 'audit event still belongs to the installation';
 END IF;
 IF TG_OP='INSERT' THEN PERFORM audit_append(NEW,false); ELSE PERFORM audit_append(OLD,true); END IF;
 RETURN NULL;
END $$;

LOCK TABLE audit_events IN SHARE ROW EXCLUSIVE MODE;
DO $$
DECLARE e audit_events;
BEGIN
 FOR e IN SELECT * FROM audit_events WHERE owner_id=1 ORDER BY seq LOOP
  PERFORM audit_append(e,false);
 END LOOP;
END $$;
CREATE TRIGGER audit_history AFTER INSERT OR DELETE OR UPDATE ON audit_events
 FOR EACH ROW EXECUTE FUNCTION audit_capture();
