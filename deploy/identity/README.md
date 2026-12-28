# Enterprise sign-in

Open LMS is an OpenID Connect client. Keycloak handles the SAML 2.0 protocol and LDAP user federation. You can use either source separately or have a SAML provider backed by an LDAP directory. See the [Keycloak administration guide](https://www.keycloak.org/docs/latest/server_admin/) for identity brokering and user federation.

1. In your trusted realm create a confidential OpenID Connect client with standard flow and PKCE S256. Register each exact HTTPS callback, for example `https://learn.example.org/api/auth/sso/enterprise/callback`. Restrict the client to the directories and organizations that can authenticate on those hosts.
2. For SAML, add a SAML v2.0 identity provider. Import the provider's metadata, verify the signing certificate, validate signatures and map a stable subject and authoritative email. Register Keycloak's broker endpoint as the assertion consumer. For LDAP, configure read-only user federation with LDAPS, a trusted CA and a bind account limited to the required subtree. Map the username, stable identifier and email.
3. Set `ENTERPRISE_ISSUER` to the realm issuer, for example `https://login.example.org/realms/training`, and set `ENTERPRISE_CLIENT_ID` and `ENTERPRISE_CLIENT_SECRET`. The issuer must supply an email it has verified for initial linking. Anyone able to set another user's verified email at the broker could claim their invitation. Do not allow user edits to this claim.
4. Provision the person in the intended branch. Users can also request an account when sign-up allows it. Test with a learner first. Roles and branch membership are administered inside Open LMS. Disable leavers in Open LMS as well, for example via SCIM.

## Loopback integration test

The local fixture uses disposable credentials, plain LDAP on a Docker network and HTTP on loopback. Keep these realm files and passwords out of production. The test imports a local account, creates a second realm using OpenLDAP, configures signed SAML and imports its public certificate into the broker. It verifies both login paths from a browser.

Build the embedded executable, set `DATABASE_URL` to an empty local test database and run from the repository root.

```sh
docker compose -f deploy/identity/compose.yml up -d
until curl -fsS http://127.0.0.1:58082/realms/training-test >/dev/null; do sleep 3; done
docker compose -f deploy/identity/compose.yml exec -T lms-check-ldap \
  ldapadd -x -D cn=admin,dc=example,dc=org -w test-directory < deploy/identity/staff.ldif
node deploy/identity/federation.mjs
export ENTERPRISE_ISSUER=http://127.0.0.1:58082/realms/training-test
export ENTERPRISE_CLIENT_ID=training ENTERPRISE_CLIENT_SECRET=only-for-the-loopback-test
(cd web && TEST_FEDERATION=1 npx playwright test identity --workers=1)
docker compose -f deploy/identity/compose.yml down -v
```
