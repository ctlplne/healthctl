-- Consent and rights handling live outside the history and model context.
-- No narrative, contact details for a requester, or medical evidence here.
CREATE TABLE service_desk (
    owner_id smallint PRIMARY KEY CHECK(owner_id=1) REFERENCES owners ON DELETE CASCADE,
    revision integer NOT NULL CHECK(revision>0),
    mailbox text NOT NULL CHECK(octet_length(mailbox)<=160)
);
CREATE TABLE service_requests (
    receipt text PRIMARY KEY CHECK(receipt ~ '^[0-9a-f]{24}$'),
    owner_id smallint NOT NULL CHECK(owner_id=1) REFERENCES owners ON DELETE CASCADE,
    visit_id text REFERENCES visits ON DELETE SET NULL,
    source text NOT NULL CHECK(source IN ('visit','operator')),
    category text NOT NULL CHECK(category IN ('access','correction','deletion','consent','incident')),
    state text NOT NULL DEFAULT 'received' CHECK(state IN ('received','verified','contained','reviewed','completed','declined','closed')),
    revision integer NOT NULL DEFAULT 1 CHECK(revision>0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX service_visit_active ON service_requests(visit_id,category)
    WHERE visit_id IS NOT NULL AND state NOT IN ('completed','declined','closed');
CREATE INDEX service_requests_queue ON service_requests(owner_id,updated_at);
