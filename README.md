# Open LMS

An open-source LMS for internal staff training. It aims for a feature set similar to TalentLMS, with a fast backend and fast builds.

**Status:** phase 1 is complete, which is enough to run real courses:

- Courses with text, images, video, audio, PDF, embedded pages and quizzes
- Six types of questions, a question bank for each course, random questions, time limits and attempt limits
- Assignment to people and groups, with due dates and email
- Import and export of users with Excel and CSV
- Progress by course, person and group, with Excel export, and a log of who did what
- Your own name, color and logo, in English and Vietnamese

- [Feature plan and roadmap](docs/plan.md), tracked as [milestones](https://github.com/1112145/open-lms/milestones)
- [Technology, architecture and measured speed](docs/technology.md)

"Open LMS" is a working name, because a commercial product already uses it. See "Open decisions" in the plan.

## Run it on a server

You need Docker, Go and Node.js 24 to build the image, and a mail server for invitations.

```sh
make image
cp .env.example .env   # then fill it in
docker compose up -d --wait web worker
docker compose run --rm web create-admin -email you@example.com -name "Your Name"
```

The last command prints a link for choosing your password. The web server listens on `127.0.0.1:8080`, so put a reverse proxy with HTTPS, such as Caddy or nginx, in front of it.

Back up the `db` and `files` volumes. Uploaded files are in `files` unless you configure S3 in `.env`.

The name, color and logo are under Settings. To use your own domain, point it at the server, set `BASE_URL` to the new address in `.env` and run `docker compose up -d --wait web worker`.

If your reverse proxy limits the size of requests, raise that limit to `MAX_UPLOAD_MB`.

To update, run `make image` and `docker compose up -d --wait web worker` again. The database is updated first, and the web server is unavailable for a few seconds.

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
