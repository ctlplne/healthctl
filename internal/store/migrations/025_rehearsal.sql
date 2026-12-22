-- Only the simulation administrator can maintain this aggregate worksheet.
-- No free text, contact, credentials, patient rows or usual-process records.
CREATE TABLE rehearsal_exercise (
 owner_id smallint PRIMARY KEY CHECK(owner_id=2) REFERENCES owners ON DELETE CASCADE,
 revision integer NOT NULL CHECK(revision>0),
 started_at timestamptz NOT NULL DEFAULT now(),
 ended_at timestamptz,
 department text NOT NULL CHECK(department IN ('general','respiratory','metabolic')),
 usual_seconds integer NOT NULL CHECK(usual_seconds BETWEEN 0 AND 86400),
 missing jsonb NOT NULL CHECK(jsonb_typeof(missing)='array'),
 assisted boolean NOT NULL DEFAULT false
);
