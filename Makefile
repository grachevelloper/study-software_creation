.PHONY: test test-unit lint frontend check run smoke compose-check up backup

test:
	@test -n "$(TEST_DATABASE_URL)" || (echo 'Set TEST_DATABASE_URL to a dedicated PostgreSQL test database'; exit 1)
	go test -race -coverpkg=markdown-notes,markdown-notes/internal/insights -coverprofile=coverage.out . ./internal/... ./cmd/...
	go run ./cmd/coverage -file coverage.out -min 70

test-unit:
	go test . ./internal/... ./cmd/...

lint:
	@test -z "$$(gofmt -l *.go internal/*/*.go cmd/*/*.go)" || (gofmt -l *.go internal/*/*.go cmd/*/*.go; exit 1)
	go vet . ./internal/... ./cmd/...
	golangci-lint run . ./internal/... ./cmd/...
	cd frontend && npm run lint && npm run format:check

frontend:
	cd frontend && npm ci && npm run build && npm run test:coverage

check: lint test frontend

run:
	go run .

smoke:
	go run ./cmd/smoke http://127.0.0.1:8080

compose-check:
	docker compose config --quiet

up:
	docker compose up --build -d --wait --wait-timeout 180

backup:
	bash deploy/backup.sh
