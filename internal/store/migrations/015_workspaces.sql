-- The existing owner keeps its ID and data. ID 2 is a non-login namespace.
ALTER TABLE owners DROP CONSTRAINT owners_id_check;
ALTER TABLE owners ADD CONSTRAINT workspace_kind CHECK (
    id = 1 OR (id = 2 AND octet_length(password_hash)=0 AND provider->>'kind'='demo')
);
ALTER TABLE owners ADD COLUMN created_at timestamptz NOT NULL DEFAULT now();
ALTER TABLE visits ADD COLUMN clinician_id integer REFERENCES clinic_accounts(id) ON DELETE SET NULL;
CREATE INDEX visits_assignment ON visits(owner_id,clinician_id,visit_day);
-- No previous account receives an assignment during upgrade.
ALTER TABLE model_jobs ADD COLUMN lease_until timestamptz;
CREATE UNIQUE INDEX model_jobs_one_running ON model_jobs(encounter_id) WHERE status='running';
CREATE TABLE visit_documents (
    id text PRIMARY KEY,
    encounter_id text NOT NULL REFERENCES encounters ON DELETE CASCADE,
    author integer NOT NULL,
    revision bigint NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    payload bytea NOT NULL
);
CREATE INDEX visit_documents_history ON visit_documents(encounter_id,author,created_at);
ALTER TABLE model_jobs ADD COLUMN visit_session bytea;
