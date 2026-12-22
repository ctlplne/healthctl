-- No match values, offsets, prompts or intermediate text.
ALTER TABLE model_operations ADD COLUMN redaction_version text,
    ADD COLUMN redaction_count integer CHECK (redaction_count>=0);
