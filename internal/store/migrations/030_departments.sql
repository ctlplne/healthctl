-- As with org_identities, the scope is an opaque authorization label.
-- Unclassified registrations remain local. Historical assignments cannot
-- establish an approved department for a whole clinic registration.
ALTER TABLE patients ADD COLUMN department text NOT NULL DEFAULT '' CHECK(length(department)<=80);
CREATE INDEX registration_department ON patients(owner_id,department,created_at);

CREATE FUNCTION account_department(candidate integer) RETURNS text
LANGUAGE sql STABLE SET search_path FROM CURRENT AS $$
 SELECT coalesce((SELECT department FROM org_identities WHERE account=candidate),'')
$$;
WITH closed AS (
 UPDATE visits SET clinician_id=NULL,observer_id=NULL,link_digest=NULL,link_expires_at=NULL,link_issuer=NULL
 WHERE account_department(clinician_id)<>'' OR account_department(observer_id)<>''
    OR account_department(link_issuer)<>''
 RETURNING owner_id,id,patient_id
)
INSERT INTO audit_events(owner_id,actor,event,patient_id)
 SELECT owner_id,'system','department_review_required '||id,patient_id FROM closed;

CREATE FUNCTION check_visit_scope() RETURNS trigger
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
DECLARE scope text;
BEGIN
 SELECT department INTO STRICT scope FROM patients
 WHERE id=NEW.patient_id AND owner_id=NEW.owner_id FOR SHARE;
 IF (NEW.clinician_id IS NOT NULL AND account_department(NEW.clinician_id)<>scope)
 OR (NEW.observer_id IS NOT NULL AND account_department(NEW.observer_id)<>scope)
 OR (NEW.link_issuer IS NOT NULL AND account_department(NEW.link_issuer)<>scope)
 THEN RAISE EXCEPTION 'visit department mismatch' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER visit_scope BEFORE INSERT OR UPDATE OF clinician_id,observer_id,link_issuer,patient_id ON visits
 FOR EACH ROW EXECUTE FUNCTION check_visit_scope();

CREATE OR REPLACE FUNCTION audit_append(e audit_events, gone boolean) RETURNS void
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
 IF actor_role NOT IN ('owner','staff','clinician','vitals','patient','operator','auditor','clinical_lead') THEN actor_role := 'system'; END IF;
 IF kind NOT IN ('signed_in','access','account_created','account_removed',
  'patient_created','patient_deleted','visit_link_issued','visit_opened','visit_history_started',
  'visit_revoked','provider_selected','download','draft_created','draft_edited','document_approved',
  'document_print_authorized','document_copy_authorized','measurement_export','test_lab_accepted',
  'observer_assigned','arithmetic_exercise','encounter_deleted','entered_evaluation','evaluation_reset',
  'audit_export','audit_verified','oidc_login','identity_revoked','retention_changed','maintenance_started',
  'maintenance_ended','collection_activated','collection_withdrawn',
  'department_review_required','department_assigned','assignment_changed','recheck_scheduled',
  'recheck_completed','recheck_cancelled','emergency_granted','emergency_read','emergency_revoked',
  'emergency_denied','emergency_reviewed') THEN kind := 'other'; END IF;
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
