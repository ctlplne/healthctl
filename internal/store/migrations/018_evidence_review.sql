-- Preserve earlier installations and their version-event history.
ALTER TABLE evidence_versions DROP CONSTRAINT evidence_versions_status_check;
ALTER TABLE evidence_versions ADD CONSTRAINT evidence_versions_status_check
    CHECK (status IN ('active','retired','withdrawn','quarantined'));
