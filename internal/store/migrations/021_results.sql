ALTER TABLE visits ADD COLUMN lab_revision integer NOT NULL DEFAULT 0;
CREATE TABLE received_results (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_id integer NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    visit_id text NOT NULL REFERENCES visits(id) ON DELETE CASCADE,
    revision integer NOT NULL CHECK (revision > 0),
    message_key bytea NOT NULL,
    order_key bytea NOT NULL,
    payload bytea NOT NULL,
    UNIQUE(owner_id,message_key),
    UNIQUE(visit_id,revision)
);
CREATE INDEX results_order ON received_results(owner_id,order_key,id DESC);
