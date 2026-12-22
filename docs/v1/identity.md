# Organization directory pilot

2026-12-21 · Migration 023. Use fictional staff and a test tenant. No live institution or external integration authorized. An installation can run with only local identity. This additional mode requires a private HTTPS clinic with secure cookies. Verify local recovery, a current encrypted backup and administrator access before changing identity policy. Begin with a separate installation.

## Prepare the directory

1. Configure an [OpenID Connect](https://openid.net/specs/openid-connect-core-1_0.html) confidential client for the installation. Register the exact HTTPS public origin followed by `/api/org/callback`. Require the authorization code flow, S256 PKCE, client_secret_basic, openid and groups. Keep the issuer and three fixed endpoints on one HTTPS host distinct from the application. The app does no dynamic discovery. Limit egress to these reviewed destinations. Strip query strings and headers from proxy logs.
2. Require an RS256 or ES256 ID token for only this client. Include a stable subject, nonce, auth_time, groups array, amr containing mfa and the configured acr. Never use email for matching. Require a new authentication for each sign-in. Keep clocks synchronized. A SAML-only institution would need a separately authorized identity broker that enforces the same conditions. Native SAML and broker interoperability are unverified.
3. Set a random directory-only bearer secret of at least 32 characters. Keep it separate from the OIDC secret. Mount this JSON as `.secrets/identity.json` with permissions restricted to the application. Replace every placeholder privately. Keep it outside source control and release payloads.

```json
{
  "issuer": "https://id.example.invalid",
  "authorizationUrl": "https://id.example.invalid/authorize",
  "tokenUrl": "https://id.example.invalid/token",
  "keysUrl": "https://id.example.invalid/keys",
  "clientId": "fictional-clinic",
  "clientSecret": "",
  "scimToken": "",
  "acr": "fixture-mfa",
  "groups": {
    "clinic-desk": {"department":"Example", "role":"staff"},
    "clinic-vitals": {"department":"Example", "role":"vitals"},
    "clinic-physicians": {"department":"Example", "role":"clinician"}
  }
}
```

4. Add `-f compose.identity.yaml` after the HTTPS site configuration and recreate the application in a maintenance window. If the file, TLS or required settings are missing, the configured service refuses to start. Directory mode disables local clinic account logins and their existing sessions. The owner and fictional evaluation stay local. The owner can revoke access. Keep the owner credential in a separate controlled recovery procedure. The identity provider cannot issue an owner session.
5. Sign in to the directory from the login page only. A failed sign-in needs a fresh attempt. An expired MFA window requires signing out and authenticating again before a protected export. If the directory fails, use the local owner for recovery. Never turn off federation just to restore access to a health record. Check role, roster, assignments and expired sessions before reopening service.

## Provision and withdraw

This is a narrow [SCIM 2.0](https://www.rfc-editor.org/rfc/rfc7644.html) Users interface. Limit it to the trusted directory on a private network. Use HTTPS, the directory bearer header only and application/scim+json. No browser sessions. POST to `/scim/v2/Users` with this shape. Use the exact OIDC subject as externalId. Select one role value matching a configured group. The IdP must independently assert membership on every login. Department is recorded for display. It cannot grant visit access. Clinician access still requires assignment.

```json
{"schemas":["urn:ietf:params:scim:schemas:core:2.0:User"],"externalId":"fixture-subject","userName":"example-doctor","displayName":"Example Clinician","active":true,"roles":[{"value":"clinic-physicians"}]}
```

Save the returned id. GET that path with /id appended for nonsecret membership state. Only a keyed digest of the subject is stored. PUT a full representation with active false to revoke local sessions and assignments. All replacements end existing sessions. Reassignment must be deliberate after reactivation. DELETE removes the local account. Group, username or subject changes require reprovisioning. Deleting the identity does not delete clinical records. Verify that the removed user cannot reopen a page, export or receive new visits. Review outstanding visit links individually and revoke or replace as appropriate. No collection search, PATCH, group endpoint, vendor automation, automatic provisioning on sign-in or continuous group sync. Send deactivations promptly.

For a disconnected institution, stage a local issuer with a locally trusted certificate and test that no public discovery is needed. Host, issuer, account roles, client, scopes, endpoint changes, revocation, emergency procedure, delegated site administration and real identity systems require site verification. The local test uses a disposable TLS issuer and no outside network.

```sh
python3 scripts/test_postgres.py 'TestDirectoryPostgres|TestOrgConfiguration|TestAuditIntegrityPostgres'
```

## SAML 2.0 alternative · synthetic exercise

Use one protocol at a time. The service provider uses [crewjam/saml](https://pkg.go.dev/github.com/crewjam/saml) v0.6.3. Configure the same mounted server-only JSON, selecting protocol `saml`. Keep issuer, authorizationUrl, scimToken, groups and acr. Remove clientId, clientSecret, keysUrl and tokenUrl. Supply signingCertificate as the base64 DER of the current identity provider signing certificate. Verify provenance, validity and planned rotation independently. Changing the provider policy invalidates previous organization sessions.

Register the public HTTPS clinic origin plus `/api/org/saml/sp` as the entity ID. Configure `/api/org/saml` on the same origin for the POST assertion consumer. The service initiates via Redirect. The locally pinned issuer and sign-in URL must share one HTTPS host. Require a signed response or signed assertion, a persistent NameID matching the SCIM externalId, one audience for the service, one authentication statement, a recent authentication time and a signed groups attribute. This profile requires the exact acr value `https://refeds.org/profile/mfa` in configuration and in the signed response. An arbitrary assurance label alone cannot establish MFA. Confirm MFA independently with the site. No IdP-initiated sign-in, external metadata discovery or unsolicited responses. Request signing and encrypted assertions are unsupported in this profile.

Only the dedicated ACS accepts the configured cross-origin POST. The temporary browser binding cookie is secure, HTTP-only, lasts five minutes and is consumed once. The regular session remains same-site strict. If a browser suppresses the sign-in cookie, start a fresh flow with an approved browser. Do not change cookie protections. Directory failures leave owner recovery available. Revoke membership through SCIM before reconnecting a restored site.

Run `python3 scripts/test_postgres.py TestSAMLDirectoryPostgres`. A local synthetic issuer exercises the signed POST, MFA, group, recency, one-time exchange, staff authorization and offboarding. A browser and a site's real IdP are separate checks. Keep responses, metadata containing private information and credentials out of support logs.

## Department boundaries and the upgrade to migration 030

Use opaque department codes such as D1 and D2. These identifiers are visible in database authorization metadata. Keep personal information, diagnoses and clinical service names out of the codes. Use the same stable, case-sensitive code for the registration, observation and clinician groups serving one department. Changing a group mapping requires explicit directory reprovisioning. Existing sessions must sign in under the current policy.

1. Before upgrading, inventory open visit invitations, assignments and outstanding rechecks. Take a tested, protected backup. Older records have no verified department. The migration keeps them unclassified, clears assignments and invitations involving directory accounts and preserves the clinical history. Local practice records stay local.
2. After enabling identity, use the installation owner account in Front desk. For each older registration check all visits, choose **Registration department**, select **Review department** and confirm. This one-time action ends all existing assignments and links on this registration, including any current local visit session. Do not assign a record with visits spanning departments. There is no supported transfer or reversal across two departments.
3. Assign a clinician, assign an observer if needed, review outstanding tasks and issue a fresh visit link. Department staff see their own roster, registrations and day list. Only a clinician with the assignment can open the clinical history. A single eligible clinician within the department is assigned automatically for new visits. The owner can select a different eligible clinician.
4. Verify the two-department test in the [run log](runs.md). After disabling organization login, local staff still cannot access a classified registration. Restore the same trusted directory configuration to regain access. Owner administration and [delegated operational roles](delegation.md) remain installation-wide. Do not use separate departments for independent tenants.
