-- Household members are separate scopes of the personal owner. They have
-- no password, automatic provider selection or implicit clinical role.
CREATE SEQUENCE household_ids AS smallint START WITH 3 NO CYCLE;
ALTER TABLE owners ADD COLUMN profile_payload bytea;
ALTER TABLE owners DROP CONSTRAINT workspace_kind;
ALTER TABLE owners ADD CONSTRAINT workspace_kind CHECK (
 (id=1 AND profile_payload IS NULL)
 OR (id=2 AND profile_payload IS NULL AND octet_length(password_hash)=0 AND provider->>'kind'='demo')
 OR (id>=3 AND octet_length(password_hash)=0 AND profile_payload IS NOT NULL)
);
