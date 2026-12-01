-- Clinic mode: staff and clinician accounts under the one owner, patient
-- records, visits with a link that is the patient's credential, sessions that
-- know which account or visit they belong to, and an actor on every audit row.
-- Nothing here changes a single-user installation: the tables stay empty and
-- existing sessions and audit rows keep working as the owner's.
CREATE TABLE clinic_accounts (
  id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  owner_id smallint NOT NULL REFERENCES owners ON DELETE CASCADE,
  username text NOT NULL UNIQUE,
  password_hash bytea NOT NULL,
  role text NOT NULL CHECK (role IN ('staff', 'clinician')),
  display_name text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE patients (
  id text PRIMARY KEY,
  owner_id smallint NOT NULL REFERENCES owners ON DELETE CASCADE,
  payload bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE visits (
  id text PRIMARY KEY,
  owner_id smallint NOT NULL REFERENCES owners ON DELETE CASCADE,
  patient_id text NOT NULL REFERENCES patients ON DELETE CASCADE,
  encounter_id text UNIQUE REFERENCES encounters(id) ON DELETE SET NULL,
  visit_day date NOT NULL,
  link_digest bytea UNIQUE,
  link_expires_at timestamptz,
  created_by integer REFERENCES clinic_accounts ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX visits_day ON visits (owner_id, visit_day);
ALTER TABLE sessions ADD COLUMN account_id integer REFERENCES clinic_accounts ON DELETE CASCADE;
ALTER TABLE sessions ADD COLUMN visit_id text REFERENCES visits ON DELETE CASCADE;
ALTER TABLE audit_events ADD COLUMN actor text NOT NULL DEFAULT 'owner';
ALTER TABLE audit_events ADD COLUMN patient_id text;
