-- The original rows cover encounter work, including legacy rows without an
-- encounter identifier. A setup interview consumes interview capacity but
-- must never count as a clinical response for qualification.
ALTER TABLE model_operations
 ADD COLUMN purpose text NOT NULL DEFAULT 'encounter',
 ADD CONSTRAINT model_operation_purpose CHECK (
    purpose = 'encounter'
    OR (purpose = 'connection' AND task IN ('probe','interview') AND encounter_id IS NULL)
    OR (purpose = 'dictation' AND task = 'transcription' AND encounter_id IS NULL)
 );
