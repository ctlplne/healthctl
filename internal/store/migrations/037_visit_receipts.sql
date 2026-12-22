-- One front-desk action can register a person and open a visit together.
-- Never retain the private link or a second copy of registration data.
-- Deletion leaves only an opaque duplicate guard for this workspace.
CREATE TABLE visit_receipts (
  owner_id smallint NOT NULL REFERENCES owners ON DELETE CASCADE,
  request_hash bytea NOT NULL CHECK (octet_length(request_hash)=32),
  action_hash bytea NOT NULL CHECK (octet_length(action_hash)=32),
  visit_id text UNIQUE REFERENCES visits ON DELETE SET NULL DEFERRABLE INITIALLY DEFERRED,
  PRIMARY KEY (owner_id,request_hash)
);
