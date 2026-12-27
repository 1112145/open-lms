# Open LMS

An open-source LMS for internal staff training. It aims for a feature set similar to TalentLMS, with a fast backend and fast builds.

**Status:** phase 1 is complete, which is enough to run real courses. Phase 2, compliance and automation, is in progress. What works now:

- Courses with text, images, video, audio, PDF, embedded pages and quizzes
- Six types of questions, a question bank for each course, random questions, time limits and attempt limits
- Assignment to people and groups, with due dates and email
- Learning paths, courses that open only after others are completed, and time limits
- Rules that assign courses, learning paths and groups on their own, for example when someone joins a group
- Reminders before and after the due date, and an overview for managers of their team
- Certificates with a QR code to check them, which can expire and are then renewed by taking the course again
- Import and export of users with Excel and CSV, and optional sign-up with approval and allowed email domains
- Progress by course, learning path, person and group, with Excel export, and a log of who did what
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

The name, color, logo and domain are under Settings. To use another domain, first point it at the server and add it to the reverse proxy. Once it is saved in the settings, the links in emails use it. The address in `BASE_URL` keeps working.

Large files are uploaded in parts of up to 32 MB. A reverse proxy with a lower limit works too, but slows uploads down.

To update, run `git pull`, `docker compose pull` and `docker compose up -d --wait web worker`. The database is updated first, and the web server is unavailable for a few seconds.

To run your own build, use `make image` (it needs Go and Node.js 24) and set `IMAGE=open-lms` in `.env`.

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
| `internal/db` | Migrations and SQL queries. `store/` is generated |
| `internal/content` | Checks on lesson text and embedded pages |
| `internal/files` | Uploaded files, on local disk or S3 |
| `internal/quiz` | Checks, mixes and grades questions |
| `internal/sheet` | Reads and writes CSV and Excel files |
| `internal/jobs` | Background work and email |
| `web` | The SvelteKit frontend. Texts in both languages are in `src/lib/messages.ts` |
