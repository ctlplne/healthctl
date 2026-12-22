ALTER TABLE clinic_accounts DROP CONSTRAINT clinic_accounts_role_check;
ALTER TABLE clinic_accounts ADD CHECK (role IN ('staff','clinician','vitals'));
ALTER TABLE clinic_accounts ADD COLUMN registration boolean NOT NULL DEFAULT false;
ALTER TABLE clinic_accounts ADD CHECK (role='clinician' OR NOT registration);
ALTER TABLE visits ADD COLUMN observer_id integer REFERENCES clinic_accounts(id) ON DELETE SET NULL;
ALTER TABLE visits ADD COLUMN observation_revision integer NOT NULL DEFAULT 0;
CREATE TABLE visit_observations (
    visit_id text NOT NULL REFERENCES visits ON DELETE CASCADE,
    revision integer NOT NULL CHECK (revision>0),
    request_id text NOT NULL,
    author integer NOT NULL,
    payload bytea NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(visit_id,revision),
    UNIQUE(visit_id,request_id)
);
-- Earlier versions used encrypted references alone. New successors must
-- win a single unique predecessor slot before editing or approving.
ALTER TABLE visit_documents ADD COLUMN previous_id text;
CREATE UNIQUE INDEX visit_document_successor ON visit_documents(previous_id) WHERE previous_id IS NOT NULL;
