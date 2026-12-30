# Deploy and verify the training features

Back up PostgreSQL and file storage together before updating. Build from this checkout and deploy the same version to the web and worker processes. Run `open-lms migrate` before starting either. Compose runs migrations for you. Migrations 21–30 add content, reporting, identity and integration data, and 32 adds the connections of AI assistants. Restore both backups together if you need to undo an upgrade. A schema downgrade can discard records from newer features.

All external integrations are opt-in. See [.env.example](../.env.example) for variable names. Keep provider credentials, API tokens, database passwords and signing keys out of version control, browser logs and proxy access logs. Never use the test realms and their credentials for real accounts.

## Branches and access

Route each HTTPS hostname to the same web service, preserve the original Host including any nonstandard port and reject unknown hosts at the proxy. Unassigned aliases resolve to the main branch. Configure a separate hostname per branch. To provision a new branch and its first administrator together, run

```sh
docker compose run --rm web create-admin -branch north -domain north.example.org \
  -email admin-north@example.org -name "North Admin"
```

For another administrator, omit `-domain` and keep `-branch north`. Give the printed link to its intended recipient privately. Each branch owns its branding, users, courses and reports. Email addresses remain unique across the installation. Branch administrators can change branding. The operator provisions branch domains.

- Under **Settings → Custom roles**, grant additional course, group, reporting or announcement permissions. Assign one bundle in the user form. Permissions are additive. Editing all courses and viewing all reports also enable the course editing area. Only the built-in administrator role can manage accounts and site settings. Deleting a bundle removes its grants, including in current sessions.
- Use a [trusted identity broker](../deploy/identity/README.md) for SAML 2.0 or LDAP. Register the callback for every enabled branch.
- The [mobile reader](../mobile/README.md) pairs from the account menu. It saves plain text from unlocked page lessons and syncs completion when connectivity returns. Mobile tokens cannot sign in to the web application. Use a personal device.

## Course tools

**Video and screen capture.** Enable the optional video service and keep a worker running for HLS. In the file lesson editor upload a video, attach WebVTT or SRT subtitles per language, or use screen capture in a supported HTTPS browser. Screen capture asks the presenter to choose a source. Check the preview before attaching the recording. Recording stops at about 256 MiB. The upload limit applies separately.

**SCORM.** Set `SCORM_URL` to a separate HTTPS origin, preferably a different registrable domain. Send that host to the same service without rewriting Host. Reserve it exclusively for packages. Disable access logging of player paths, including in reverse proxies. Never set parent-domain session cookies. Limit imports to trusted course authors and reviewed packages. A package runs JavaScript and receives a learner name and a temporary credential for its launch.

Create a SCORM lesson and upload a ZIP with `imsmanifest.xml` at the root and local resources. The importer reads the default organization, up to 500 launch items, 10,000 archive entries and 2 GiB expanded. The scorm-again runtime records status, position and suspend data. All launch items must complete or pass. A replacement upload or a new enrollment starts fresh. Advanced SCORM 2004 sequencing and roll-up rules are outside this implementation. Test each vendor package for launch, resume and completion.

**Live sessions.** Publish a course and open **Live sessions**. A manual HTTPS join link works without provider credentials. For Zoom set the four `ZOOM_*` variables for a server-to-server OAuth application and host. For Teams use `TEAMS_ACCOUNT_ID` for the tenant, `TEAMS_HOST_ID` for the organizer's user ID and the client ID and secret of the application. Grant permission to create meetings for that organizer. Set `MEETING_BRANCH` to select one branch, default `main`. The instructor marks attendance. Removing an LMS entry leaves the provider meeting active. Cancel it there if needed. See the [Microsoft Graph online meeting API](https://learn.microsoft.com/en-us/graph/api/application-post-onlinemeetings?view=graph-rest-1.0) and [Zoom server-to-server OAuth](https://developers.zoom.us/docs/internal-apps/s2s-oauth/).

**Community and reporting.** Authors can moderate course discussions. A private thread is visible to that learner and course editors. Learners can rate a course after completing it. Under Settings enable rankings to show the branch's top ten and the viewer's own position. Current enrollment progress gives 10 points per lesson and 100 extra per course, with levels every 500 points and badges after 1, 5 and 10 completed courses. Rankings default to off. Link skills to courses and built-in roles to show earned skills and suggestions among assigned courses. Reports show 14 days of sign-ins and completions plus overdue counts. Work awaiting grading does not count as overdue.

**AI.** Configure `AI_URL` with the full chat completions endpoint, `AI_MODEL`, optional `AI_KEY` and `AI_BRANCH` (default `main`). The provider must return JSON objects. Use HTTPS or a loopback development server. Review the provider's data retention policy before enabling. The selected document text, course text for translation, or the learner's question and current lesson text will be sent to that provider. Each web process allows 30 requests per account per hour.

Use TXT, Markdown, DOCX or PPTX to create a draft with lessons and single-choice questions. The request limit is 10 MiB and extracted document text is limited to 80,000 bytes. Translation creates a linked English or Vietnamese draft, retaining attachments and leaving learners and their results on the original. Review content and answer keys before confirming review and publishing. The tutor quotes the current unlocked lesson. A matching excerpt is required to show an answer. Verify the interpretation against the source.

## Videos in Open VOD

An uploaded video is not encrypted, and whoever can watch it can also save the file. [Open VOD](https://github.com/1112145/open-vod) keeps videos encrypted and plays them only for people with a token. Open LMS signs such a token each time somebody opens a lesson.

1. In Open VOD, open **Settings**. Add the address of this site, such as `https://lms.example.com`, to the sites that may embed the player. To show the learner's email address over the video, turn on watermarks.
2. In `.env` of Open LMS, set `OPEN_VOD_URL` to the address of the player, without a path, and `OPEN_VOD_KEY_ID` and `OPEN_VOD_SECRET` to the embed secret from the same settings. Set `OPEN_VOD_BRANCH` for another branch than `main`. Restart the web server.
3. Authors copy the embed code of a video in Open VOD. In a course, they add a lesson of the type **Embedded page**, paste the code and save. The video appears below the field.

Good to know:

- Only learners who have the course and may open the lesson get a token. It lasts an hour. The page fetches a new one while a longer video plays, and that fails once the learner no longer has the course.
- The settings belong to one library of Open VOD. Videos of other libraries do not play. Every author in the branch can embed every video of the library whose address they know.
- Open VOD gets the numeric user ID and the email address of the viewer, and keeps them with its sessions.
- To replace the embed secret, add a new one in Open VOD, change it here and then retire the old one.
- AES-128 is not DRM. See the [security model](https://github.com/1112145/open-vod/blob/main/docs/security.md) of Open VOD for what it stops.

| What you see | Reason |
|---|---|
| "This site is not connected to the Open VOD with this video" when saving | `OPEN_VOD_URL` is missing or is not the address in the embed code, or the course is in another branch |
| The browser refuses to show the frame | The address of this site is not in the settings of Open VOD |
| "This link does not give access…" | The key ID or the secret is wrong, or the video is in another library |

## AI assistants

People can connect Claude, ChatGPT, Gemini and other assistants to their account. This is off until an administrator turns it on under **Settings → AI assistants**, separately for each branch. There are no variables to set, but the site has to be reachable from the internet over HTTPS, and `/mcp`, `/oauth/` and `/.well-known/` must not be behind bot protection. The [guide for assistants](mcp.md) has the setup of each assistant, a check with `curl`, the security rules and the solutions to common problems.

Lessons, names, email addresses and progress leave the server when an assistant reads them. Review the terms of its provider first.

## API, SCIM and webhooks

Create a key in **Settings → API keys** and copy it once. Send `Authorization: Bearer <key>` to the correct branch host. Use a separate key for each integration. Deleting a key, disabling the owner or removing their administrator role revokes access. The server publishes the contract at `/api/openapi.yaml`.

| Scope | Routes |
|---|---|
| users.read | GET /api/v1/users |
| courses.read | GET /api/v1/courses |
| progress.read | GET /api/v1/progress |
| directory.sync | GET and POST /api/scim/v2/Users, GET, PUT, PATCH and DELETE /api/scim/v2/Users/{id} |

The SCIM subset supports `startIndex`, `count`, and equality filters on `userName` or `externalId`. Use a unique email for the immutable username. Newly created users are learners. Send a PATCH with `{"Operations":[{"op":"replace","path":"active","value":false}]}` when a person leaves. DELETE also disables the account. Sessions and password links are revoked. Use the administrator UI for privileged users and accounts with extra roles. Group synchronization is outside the current SCIM subset.

Configure `WEBHOOK_URL` with a trusted HTTPS endpoint, `WEBHOOK_SECRET` with at least 32 random bytes and `WEBHOOK_BRANCH` (default `main`). Start the worker before generating events. A payload includes the event ID, action, actor ID, target name and time. Expect personal data in target names. Verify `X-LMS-Signature` against `sha256=` plus the lowercase hexadecimal HMAC-SHA256 of the timestamp header `X-LMS-Timestamp`, a dot, and the exact raw body. Check timestamp freshness, use a constant-time comparison, deduplicate by event ID and return a 2xx response.

The outbox persists during outages and restarts. Delivery retries start at 30 seconds and back off to one hour, stopping after 12 attempts. Inspect `webhook_outbox` for exhausted events and reset their attempts and availability only after fixing the receiver. Removing the worker configuration pauses delivery. To retire a subscription permanently, first stop its workers and archive any pending events. Deleting its branch row from `webhook_targets` also deletes the pending deliveries.

## Learning standards

These integrations use the main branch only. Configure one external service per standard.

- **xAPI 1.0.3** sends course completion statements to an external LRS through the worker. Set `XAPI_URL` to the LRS endpoint without `/statements`, plus `XAPI_USER` and `XAPI_PASSWORD`. Retries reuse the same statement ID. Accounts use the platform URL and a numeric user ID.
- **cmi5** uses the [ADL CATAPULT player](https://github.com/adlnet/CATAPULT) and its LRS. Configure its HTTPS API root ending in `/api/v1`, key, secret and numeric tenant ID in `CMI5_*`. Use a dedicated tenant and import the course into that player. Enter its numeric ID in the cmi5 lesson. Learners choose a unit by title. The list uses the learner’s language when available. Returning to the tab checks progress automatically. Use **Check completion** if the player is still saving the registration. The server requires every unit to be satisfied. Open LMS does not import cmi5 archives directly.
- **LTI 1.3** supports a resource link launch with the learner role. Register the exact HTTPS platform issuer `BASE_URL`, GET authorization endpoint `/api/lti/authorize` and key set `/api/lti/jwks`. Set the tool's login, redirect, target, client and deployment values in `LTI_*`. Supply a separate RSA private key of at least 2048 bits in PKCS#8 PEM, with escaped newlines if needed. The login hint is single-use and expires after five minutes. A launch sends a pseudonymous user ID and lesson identifier. Learners mark the lesson complete themselves. Grade passback, roster services and deep linking are outside this launch flow.

## Verification

Use disposable databases and test credentials. Run `sqlc diff`, `go vet ./...`, `go test ./...`, `cd web && npm run check` and the embedded browser suite as described in the [README](../README.md). Additional checks include the following.

- Set `SCORM_SAMPLES` to a directory with the [Rustici runtime samples](https://scorm.com/scorm-explained/technical-scorm/golf-examples/) named `RuntimeBasicCalls_SCORM12.zip` and `RuntimeBasicCalls_SCORM20043rdEdition.zip` to exercise the actual packages in Playwright. Without this setting the tests use the small local fixtures.
- Run the [broker tests](../deploy/identity/README.md) and [mobile checks](../mobile/README.md) separately.
- Set `TEST_XAPI_VALIDATOR=1` with `@learninglocker/xapi-validation` available on Node's module path to validate the generated test statement. Set `TEST_CATAPULT` to the test API root, `TEST_UNIT` to the imported course ID and the three CATAPULT credential variables to exercise a real player. Its first unit must have a public HTTPS launch address. For the complete browser flows, the optional CATAPULT fix and the ADL package and runtime checks, follow the [interoperability guide](../deploy/standards/README.md).
- Automated checks use simulated AI, Zoom and Teams responses. Validate with approved accounts and non-sensitive content before deployment. Verify provider-specific SCIM mappings, actual end-to-end cmi5 progress against the production LRS, LTI interoperability with the selected tool and signed device builds. These tests do not confer standards certification.
