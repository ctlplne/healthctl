-- Sessions and authenticators never travel with portable backups. Retain
-- the event for audit without requiring any excluded row on restore.
-- End outstanding grants from the initial development schema on upgrade.
UPDATE emergency_access SET revoked_at=now() WHERE revoked_at IS NULL AND read_at IS NULL;
DROP VIEW emergency_status;
ALTER TABLE emergency_access DROP COLUMN issuer;
ALTER TABLE sessions ADD COLUMN disclosure_ref uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE;
ALTER TABLE emergency_access ADD COLUMN issuer_ref uuid;

-- disclosure_ref is a random row identifier only. It cannot authenticate
-- a request. A restored session table has no references matching a grant.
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
 LEFT JOIN sessions s ON s.disclosure_ref=g.issuer_ref AND s.owner_id=1 AND s.account_id IS NULL AND s.visit_id IS NULL;
