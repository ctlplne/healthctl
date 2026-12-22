-- Use the existing encrypted, revision-bound, immutable document chain.
-- No dates, task text or patient names are copied to a scheduling table.
ALTER TABLE visit_documents ADD COLUMN is_recheck boolean NOT NULL DEFAULT false;
CREATE INDEX assigned_rechecks ON visit_documents(author,encounter_id) WHERE is_recheck;
