# Open LMS

An open-source LMS for internal staff training. It aims for a feature set similar to TalentLMS, with a fast backend and fast builds.

This checkout includes course delivery, compliance automation and organization features. See the [deployment and verification guide](docs/operations.md) before enabling external integrations. The [iOS and Android reader](mobile/README.md) is a development build for offline text lessons.

Open **User guide** on the sign-in page or in the account menu to read the guide in English or Vietnamese. The public route is `/guide`. Individual topics have stable links such as `/guide?topic=offline`. Search works across both languages, including Vietnamese without accents. Content lives in [topics.ts](web/src/routes/guide/topics.ts).

- Courses with text, images, video, audio, PDF, Word, PowerPoint, embedded pages and quizzes
- Video in several qualities, so that it also plays on slow connections, with subtitles in several languages
- Six types of questions, a question bank for each course, random questions, time limits and attempt limits
- Question import from Excel, CSV, GIFT and Aiken files, with a look at the questions and the mistakes before anything is saved
- Assignments that learners hand in as text or files, graded with a score and feedback
- Surveys, anonymous if you like, with results on the course page and in Excel
- Assignment to people and groups, with due dates and email
- Learning paths, courses that open only after others are completed, and time limits
- Rules that assign courses, learning paths and groups on their own, for example when someone joins a group
- Reminders before and after the due date, and an overview for managers of their team
- Certificates with a QR code to check them, which can expire and are then renewed by taking the course again
- Sign-in with a password, Google or Microsoft, and optional sign-up with approval and allowed email domains
- Announcements for everybody or for groups, and a calendar with everything that is due
- Import and export of users with Excel and CSV
- Progress by course, learning path, person and group, with Excel export, and a log of who did what
- Your own reports on progress and certificates, to download or to send by email every day, week or month
- Separate branches with their own users, courses, name, color, logo and domain, in English and Vietnamese
- SCORM 1.2 and 2004 on a separate host, plus screen recording in supported browsers
- Encrypted videos from [Open VOD](https://github.com/1112145/open-vod), embedded with a token for each learner. See the [operations guide](docs/operations.md#videos-in-open-vod)
- Live sessions with a meeting link or Zoom and Teams integration, attendance and course discussions
- Course ratings, optional rankings, badges, skills and learning suggestions
- Activity and completion charts, scoped REST keys, signed webhooks and SCIM user provisioning
- Custom roles and optional sign-in through a SAML or LDAP identity broker
- Claude, ChatGPT and Gemini can answer questions about your courses and write drafts, over the Model Context Protocol. See the [setup guide](docs/mcp.md), also [in Vietnamese](docs/mcp.vi.md)
- Optional AI drafts, linked translations with instructor review and a tutor with lesson citations
- Optional xAPI completion delivery, cmi5 through CATAPULT and LTI 1.3 resource launches

- [Feature plan and roadmap](docs/plan.md), tracked as [milestones](https://github.com/1112145/open-lms/milestones)
- [Technology, architecture and measured speed](docs/technology.md)

"Open LMS" is a working name, because a commercial product already uses it. See "Open decisions" in the plan.

## Run it on a server

You need Docker, and a mail server for invitations. Until email works, you can create a link for choosing a password under Users and send it yourself.

```sh
git clone https://github.com/1112145/open-lms && cd open-lms
cp .env.example .env   # then fill it in
docker compose up -d --wait web worker
docker compose run --rm web create-admin -email you@example.com -name "Your Name"
```

The last command prints a link for choosing your password. The web server listens on `127.0.0.1:8080`, so put a reverse proxy with HTTPS, such as Caddy or nginx, in front of it.

Back up the `db` and `files` volumes. Uploaded files are in `files` unless you configure S3 in `.env`.

Word and PowerPoint files are shown on the page if you turn on the converter for them in `.env`. It is [Gotenberg](https://gotenberg.dev) with LibreOffice and runs in a container of its own. Without it, people download these files.

Videos are always played. With the converter for them, which is turned on in the same place, there are also versions for slower connections, and kinds of video that browsers do not know can be watched too. It uses [ffmpeg](https://ffmpeg.org) and works in the background, where one minute of video takes about one to two minutes on two processor cores. Learners watch the original until it is done. The versions need up to 70 MB for each minute of a video in 1080p, and usually much less.

The name, color, logo and domain are under Settings. To use another domain, first point it at the server and add it to the reverse proxy. Once it is saved in the settings, the links in emails use it. The address in `BASE_URL` keeps working.

Large files are uploaded in parts of up to 32 MB. A reverse proxy with a lower limit works too, but slows uploads down.

To update, run `git pull`, `docker compose pull` and `docker compose up -d --wait web worker`. The database is updated first, and the web server is unavailable for a few seconds.

To run your own build, use `make image` (it needs Go and Node.js 24) and set `IMAGE=open-lms` in `.env`. If you use the converter for videos, use `make video-image` too.

### Sign in with Google or Microsoft

This is optional, and passwords keep working. Register the site once, then fill in `.env` and start `web` again.

| | Google | Microsoft Entra ID |
|---|---|---|
| Register at | [Clients](https://console.developers.google.com/auth/clients) in the Google Cloud Console: a client for a web application | [Entra admin center](https://entra.microsoft.com), under "App registrations": an app for a single tenant |
| Redirect address | `BASE_URL/api/auth/sso/google/callback` | `BASE_URL/api/auth/sso/microsoft/callback`, for the platform "Web" |
| Fill in | `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | `MICROSOFT_TENANT_ID`, `MICROSOFT_CLIENT_ID`, and a client secret as `MICROSOFT_CLIENT_SECRET`. It expires after two years at most |

If a domain is set in the settings, register the same address on that domain too.

People are recognized by their email address the first time. Everybody else follows the settings for sign-up. Google vouches only for Gmail and Google Workspace addresses, so other Google accounts have to use a password.

## Develop

```sh
make dev-services      # PostgreSQL, and a mail catcher at http://localhost:8025
export DATABASE_URL=postgres://postgres:postgres@localhost:5432/postgres
export BASE_URL=http://localhost:5173

go run ./cmd/open-lms migrate
go run ./cmd/open-lms create-admin -email you@example.com -name "Your Name"
go run ./cmd/open-lms serve      # in one terminal
go run ./cmd/open-lms worker     # in another, for email, conversions and event delivery
cd web && npm ci && npm run dev  # in a third, then open http://localhost:5173
```

| Command | What it does |
|---|---|
| `make test` | Backend tests and frontend type checks |
| `make e2e` | Builds everything and tests it in a browser (run `npx playwright install chromium` in `web/` once) |
| `make generate` | Updates the Go code after a change to a migration or a query |
| `make build` | Builds `bin/open-lms`, a single file that includes the frontend |

Pushing a tag such as `v0.1.0` publishes the images. Tag only commits that passed CI.

## Where things are

| Path | Contents |
|---|---|
| `cmd/open-lms` | The commands: `serve`, `worker`, `video`, `migrate`, `create-admin` |
| `internal/httpapi` | API routes with their access rules, `openapi.yaml`, and the tools for AI assistants |
| `internal/auth` | Passwords, roles and permissions |
| `internal/sso` | Sign-in with Google and Microsoft |
| `internal/oauth` | The rules by which AI assistants get permission to work for a person |
| `internal/db` | Migrations and SQL queries. `store/` is generated |
| `internal/content` | Checks on lesson text and embedded pages |
| `internal/openvod` | Tokens for videos in Open VOD |
| `internal/files` | Uploaded files, on local disk or S3 |
| `internal/convert` | Makes PDFs of Word and PowerPoint files, and versions of videos |
| `internal/subtitle` | Reads files with subtitles |
| `internal/quiz` | Checks, mixes and grades questions |
| `internal/quizfile` | Reads questions from Excel, CSV, GIFT and Aiken files |
| `internal/sheet` | Reads and writes CSV and Excel files |
| `internal/report` | Reports on progress and certificates, for downloads and email |
| `internal/jobs` | Background work and email |
| `web` | The SvelteKit frontend. Texts in both languages are in `src/lib/messages.ts` |
