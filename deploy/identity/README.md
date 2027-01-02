# Enterprise sign-in

Open LMS is an OpenID Connect client. Keycloak handles the SAML 2.0 protocol and LDAP user federation. You can use either source separately or have a SAML provider backed by an LDAP directory. See the [Keycloak administration guide](https://www.keycloak.org/docs/latest/server_admin/) for identity brokering and user federation.

1. In your trusted realm create a confidential OpenID Connect client with standard flow and PKCE S256. Register each exact HTTPS callback, for example `https://learn.example.org/api/auth/sso/enterprise/callback`. Restrict the client to the directories and organizations that can authenticate on those hosts.
2. For SAML, add a SAML v2.0 identity provider. Import the provider's metadata, verify the signing certificate, validate signatures and map a stable subject and authoritative email. Register Keycloak's broker endpoint as the assertion consumer. For LDAP, configure read-only user federation with LDAPS, a trusted CA and a bind account limited to the required subtree. Map the username, stable identifier and email.
3. Set `ENTERPRISE_ISSUER` to the realm issuer, for example `https://login.example.org/realms/training`, and set `ENTERPRISE_CLIENT_ID` and `ENTERPRISE_CLIENT_SECRET`. The issuer must supply an email it has verified for initial linking. Anyone able to set another user's verified email at the broker could claim their invitation. Do not allow user edits to this claim.
4. Provision the person in the intended branch. Users can also request an account when sign-up allows it. If you decide who gets an account at the provider, set `ENTERPRISE_OPEN=true` instead: everyone there then becomes a learner of the branch whose address they open when they first sign in, without approval and with any email domain. The sign-up form and the other providers keep their settings. Test with a learner first. Roles and branch membership are administered inside Open LMS. Disable leavers in Open LMS as well, for example via SCIM.

Signing out of Open LMS does not sign people out at the provider, which may then let them straight back in. **Use another organization account** on the sign-in page asks it to show its own sign-in page again, with `prompt=login` of OpenID Connect.

## authentik

Create an **OAuth2/OpenID Provider** with the callback above, a signing key and an application, and set `ENTERPRISE_ISSUER` to `https://login.example.org/application/o/<application>/`. authentik says about every address that it is not verified, and Open LMS then refuses people without a linked account. [Replace the `email` scope mapping](https://docs.goauthentik.io/add-secure-apps/providers/oauth2/verify-email-address/) with one that returns `email_verified: true` for the addresses that only administrators can set.

## Loopback integration test

The local fixture uses disposable credentials, plain LDAP on a Docker network and HTTP on loopback. Keep these realm files and passwords out of production. The test imports a local account, creates a second realm using OpenLDAP, configures signed SAML and imports its public certificate into the broker. It verifies both login paths from a browser.

The CI browser job runs both sign-in checks. To reproduce them locally, build the embedded executable, set `DATABASE_URL` to an empty local test database and run from the repository root. The preparation script waits for Keycloak to import the realm and loads the directory once. Start with fresh containers for each run.

```sh
docker compose -f deploy/identity/compose.yml up -d --wait --wait-timeout 90
bash deploy/identity/prepare.sh
export ENTERPRISE_ISSUER=http://127.0.0.1:58082/realms/training-test
export ENTERPRISE_CLIENT_ID=training ENTERPRISE_CLIENT_SECRET=only-for-the-loopback-test
(cd web && TEST_FEDERATION=1 npx playwright test identity --workers=1)
docker compose -f deploy/identity/compose.yml down -v
```
