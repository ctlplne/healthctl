CREATE TABLE org_identities (
 account integer PRIMARY KEY REFERENCES clinic_accounts(id) ON DELETE CASCADE,
 subject_key bytea NOT NULL UNIQUE,
 group_key text NOT NULL,
 department text NOT NULL,
 active boolean NOT NULL DEFAULT true
);
ALTER TABLE sessions ADD COLUMN identity_policy bytea;
CREATE TABLE org_login_attempts (
 digest bytea PRIMARY KEY,
 nonce text NOT NULL,
 expires_at timestamptz NOT NULL DEFAULT now()+interval '5 minutes'
);

-- Do not auto-assign visits to a disabled identity or a local account while
-- the installation requires directory sign-in.
CREATE FUNCTION assignable_account(candidate integer, directory boolean) RETURNS boolean
LANGUAGE sql STABLE SET search_path FROM CURRENT AS $$
 SELECT EXISTS(SELECT 1 FROM clinic_accounts a LEFT JOIN org_identities i ON a.id=i.account
  WHERE a.id=candidate AND (a.owner_id=2 OR
   (directory AND i.active) OR (NOT directory AND i.account IS NULL)))
$$;
