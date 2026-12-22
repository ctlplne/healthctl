-- Installation-wide reservation at the dispatch boundary. No account, visit,
-- credential or text. Do not infer historical task or usage before migration.
CREATE TABLE model_request_limits (
 task text PRIMARY KEY CHECK(task IN ('probe','interview','assessment','transcription')),
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 request_limit integer CHECK(request_limit BETWEEN 0 AND 1000000000),
 period date NOT NULL DEFAULT (clock_timestamp() AT TIME ZONE 'UTC')::date,
 reserved bigint NOT NULL DEFAULT 0 CHECK(reserved>=0),
 review_required boolean NOT NULL DEFAULT false,
 changed_at timestamptz
);
INSERT INTO model_request_limits(task) VALUES ('probe'),('interview'),('assessment'),('transcription');
ALTER TABLE model_operations
 ADD COLUMN task text NOT NULL DEFAULT 'unknown' CHECK(task IN ('unknown','interview','assessment','probe','transcription')),
 ADD COLUMN repairs integer NOT NULL DEFAULT 0 CHECK(repairs>=0),
 ADD COLUMN prompt_version text NOT NULL DEFAULT '',
 ADD COLUMN schema_version text NOT NULL DEFAULT '',
 ADD COLUMN policy_version text NOT NULL DEFAULT '';
