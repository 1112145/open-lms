# Learning standards interoperability

## What was checked

- Open LMS rendered the unit title from ADL's `004-1-moveOn-Completed.zip`, launched the unit in Chromium, retrieved the satisfied registration and displayed the completed course after a reload. Rechecking that registration left one xAPI 1.0.3 course completion in SQL LRS. The player also wrote its own launch, initialization, completion, satisfaction and termination statements.
- [ADL CATAPULT at revision 806c0ba](https://github.com/adlnet/CATAPULT/tree/806c0baaa0fa99c9cb4f398ad7eb21fc5461c6e4) passed 21 package checks and 65 of 66 runtime checks with the original player. In `005-1-invalid-au`, a statement before initialization omitted a required activity group. CATAPULT indexed the absent group and returned HTTP 500. The [optional player patch](catapult-context.patch) checks for the missing group so the existing validation rejects the statement with HTTP 403. With that change all 21 package checks and all 66 runtime checks passed. These are tests of the external player with its ADL adapter. Open LMS does not install or modify a remote player.
- PyLTI1p3 2.0.0 verified an LTI 1.3 resource link launch through the OIDC redirect, platform JWKS and signed form POST. The browser checked the deployment, learner role, version and resource ID and title. Go tests separately exercise invalid redirects and reuse of a consumed launch hint. The [1EdTech conformance guide](https://standards.1edtech.org/lti/specifications/guides/conformance/conformance-guide) requires member access to the official suite. That suite was unavailable. No certification is claimed. This check covers the base launch only.

## Reproduce locally

Use isolated databases, local credentials, an embedded build of `bin/open-lms` and the Playwright dependencies in `web`. Use a local CA and a TLS certificate covering both `localhost` and `127.0.0.1`. Keep the CA and private keys outside the checkout. Run each service on loopback. The dedicated Playwright configuration accepts local test certificates and is excluded from the default browser suite.

1. Start PostgreSQL for Open LMS and MariaDB for CATAPULT. Start [SQL LRS](https://github.com/yetanalytics/lrsql/blob/main/doc/docker.md) on 127.0.0.1 port 3399 with a test key and secret. The tested image was `yetanalytics/lrsql@sha256:bf5661ab216d07175f6e429951bf53c79f6070d54812285ea4c208f991cf0a04`. Set `LRSQL_ALLOWED_ORIGINS=https://127.0.0.1:5398` since the player forwards the browser's Origin header.
2. From the Open LMS repository root run `node web/interop/proxy.mjs "$CERT" "$KEY"`. This exposes HTTPS on 5398 for CATAPULT, 5399 for the LRS and 10090 for Open LMS. The separate HTTP listener on 3400 normalizes the double slash in the ADL adapter's statement reads for Jetty. It does not change any test assertion, statement or response.
3. In a separate clone of CATAPULT check out the pinned revision. To reproduce the corrected run apply `git apply /absolute/path/to/open-lms/deploy/standards/catapult-context.patch` before starting the player. Run the player service on port 3398 with the API credentials, database and migrations described in the upstream project. Set `CONTENT_URL=https://127.0.0.1:5398/content`, `PLAYER_STANDALONE_LAUNCH_URL_BASE=https://127.0.0.1:5398` and `LRS_ENDPOINT=http://127.0.0.1:3399/xapi/`. Supply `LRS_USERNAME` and `LRS_PASSWORD`.
4. Build the [ADL package library](https://github.com/adlnet/CATAPULT/tree/806c0baaa0fa99c9cb4f398ad7eb21fc5461c6e4/lts). To test the player independently, use the stock `./lib/lms.catapult-player.js` adapter in `lts/.env`, the player API root `http://127.0.0.1:3398/api/v1/`, and `LRS_ENDPOINT=http://127.0.0.1:3400/xapi/` for the adapter's reads only. Supply its API and LRS credentials, configure Puppeteer for local Chromium and the local CA, then run `npx jest --runInBand --testTimeout=45000 runtime package` from `lts`.
5. From the Open LMS root export `CMI5_KEY` and `CMI5_SECRET` for the player API. Run the following command once to create a disposable tenant and import the unit. Keep the two printed IDs for the next steps.

```sh
NODE_EXTRA_CA_CERTS="$CA" node web/interop/import.mjs "$CATAPULT/lts/pkg/dist/004-1-moveOn-Completed.zip"
```

6. In a Python virtual environment install `PyLTI1p3==2.0.0 Flask==3.1.3 Flask-Caching==2.5.1`. Start the local tool with `REQUESTS_CA_BUNDLE="$CA" python web/interop/tool.py "$CERT" "$KEY"`.
7. For the Open LMS server and worker only, export the following environment alongside `DATABASE_URL`, `CMI5_TENANT`, the player API credentials, `XAPI_USER` and `XAPI_PASSWORD`. Generate a separate throwaway RSA key for LTI. Run `bin/open-lms migrate`, then run `bin/open-lms serve` and `bin/open-lms worker` concurrently.

```sh
export SSL_CERT_FILE="$CA" BASE_URL=https://localhost:10090 LISTEN_ADDR=127.0.0.1:8090
export CMI5_URL=https://127.0.0.1:5398/api/v1 XAPI_URL=https://127.0.0.1:5399/xapi
export LTI_LOGIN_URL=https://127.0.0.1:5397/login LTI_CLIENT_ID=training LTI_DEPLOYMENT_ID=one
export LTI_REDIRECT_URL=https://127.0.0.1:5397/launch LTI_TARGET_URL=https://127.0.0.1:5397/launch
export LTI_PRIVATE_KEY="$(openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048)"
```

8. In a separate shell set the same `DATABASE_URL`, the imported `TEST_CMI5_COURSE`, and the LRS credentials as `TEST_XAPI_USER` and `TEST_XAPI_PASSWORD`. From `web` run `npx playwright test --config playwright.interop.config.ts`. The tests create temporary administrators, courses and learner assignments. Discard the test databases, tenant and keys afterwards.
