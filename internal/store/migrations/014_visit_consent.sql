-- A visit records which version of the clinic's notice the patient (or the
-- person answering for them) agreed to, and when. Both stay empty for a visit
-- whose history has not been started.
ALTER TABLE visits ADD COLUMN consent_version text;
ALTER TABLE visits ADD COLUMN consent_at timestamptz;
