.PHONY: build web image video-image test e2e generate dev-services

# Everything in one executable.
build: web
	CGO_ENABLED=0 go build -tags embedweb -trimpath -ldflags='-s -w' -o bin/open-lms ./cmd/open-lms

web: web/node_modules
	cd web && npm run build

web/node_modules: web/package-lock.json
	cd web && npm ci && touch node_modules

image: build
	docker build -t open-lms .

# The converter for videos.
video-image: build
	docker build -t open-lms-video -f deploy/video.Dockerfile .

# Both need `make dev-services` first.
test: export TEST_DATABASE_URL ?= postgres://postgres:postgres@localhost:5432/postgres
test:
	go vet ./...
	go test ./...
	cd web && npm run check

e2e: export DATABASE_URL ?= postgres://postgres:postgres@localhost:5432/postgres
e2e: build
	cd web && npx playwright test

generate:
	go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.32.0 generate

dev-services:
	docker compose -f compose.dev.yml up -d --wait
