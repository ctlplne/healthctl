-- Existing memberships and prior audit commitments remain unchanged.
ALTER TABLE clinic_accounts DROP CONSTRAINT clinic_accounts_role_check;
ALTER TABLE clinic_accounts ADD CONSTRAINT clinic_accounts_role_check CHECK (
 role IN ('staff','clinician','vitals') OR
 (owner_id=1 AND role IN ('operator','auditor','clinical_lead'))
);

-- Extend the closed vocabulary prospectively. Never rewrite an old digest.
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
  'maintenance_ended','collection_activated','collection_withdrawn') THEN kind := 'other'; END IF;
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
