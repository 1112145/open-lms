# Open LMS

An open-source LMS for internal staff training. It aims for a feature set similar to TalentLMS, with a fast backend and fast builds.

**Status:** phase 1 is complete, which is enough to run real courses. Phase 2, compliance and automation, is in progress. What works now:

- Courses with text, images, video, audio, PDF, Word, PowerPoint, embedded pages and quizzes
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
- Your own name, color, logo and domain, in English and Vietnamese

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

The name, color, logo and domain are under Settings. To use another domain, first point it at the server and add it to the reverse proxy. Once it is saved in the settings, the links in emails use it. The address in `BASE_URL` keeps working.

Large files are uploaded in parts of up to 32 MB. A reverse proxy with a lower limit works too, but slows uploads down.

To update, run `git pull`, `docker compose pull` and `docker compose up -d --wait web worker`. The database is updated first, and the web server is unavailable for a few seconds.

To run your own build, use `make image` (it needs Go and Node.js 24) and set `IMAGE=open-lms` in `.env`.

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
go run ./cmd/open-lms worker     # in another, only needed for email
cd web && npm ci && npm run dev  # in a third, then open http://localhost:5173
```

| Command | What it does |
|---|---|
| `make test` | Backend tests and frontend type checks |
| `make e2e` | Builds everything and tests it in a browser (run `npx playwright install chromium` in `web/` once) |
| `make generate` | Updates the Go code after a change to a migration or a query |
| `make build` | Builds `bin/open-lms`, a single file that includes the frontend |

Pushing a tag such as `v0.1.0` publishes the image. Tag only commits that passed CI.

## Where things are

| Path | Contents |
|---|---|
| `cmd/open-lms` | The commands: `serve`, `worker`, `migrate`, `create-admin` |
| `internal/httpapi` | API routes with their access rules, and `openapi.yaml` |
| `internal/auth` | Passwords, roles and permissions |
| `internal/sso` | Sign-in with Google and Microsoft |
| `internal/db` | Migrations and SQL queries. `store/` is generated |
| `internal/content` | Checks on lesson text and embedded pages |
| `internal/files` | Uploaded files, on local disk or S3 |
| `internal/office` | Makes PDFs of Word and PowerPoint files |
| `internal/quiz` | Checks, mixes and grades questions |
| `internal/quizfile` | Reads questions from Excel, CSV, GIFT and Aiken files |
| `internal/sheet` | Reads and writes CSV and Excel files |
| `internal/report` | Reports on progress and certificates, for downloads and email |
| `internal/jobs` | Background work and email |
| `web` | The SvelteKit frontend. Texts in both languages are in `src/lib/messages.ts` |
