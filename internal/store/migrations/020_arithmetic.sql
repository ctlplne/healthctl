CREATE TABLE calculation_history (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 encounter_id text NOT NULL REFERENCES encounters(id) ON DELETE CASCADE,
 actor text NOT NULL,
 request_id text NOT NULL,
 input_revision integer NOT NULL,
 observation_revision integer NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 payload bytea NOT NULL,
 UNIQUE(encounter_id,actor,request_id)
);
