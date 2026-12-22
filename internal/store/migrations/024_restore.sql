-- Kept on the running host. Scheduled and portable dumps copy the table
-- definition only. The missing row forces a restricted first start.
CREATE TABLE installation_access (
 singleton boolean PRIMARY KEY CHECK (singleton),
 pending boolean NOT NULL
);
INSERT INTO installation_access VALUES(true,false);
