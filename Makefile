.PHONY: db-up db-down migrate-up migrate-down seed run test

db-up:
	docker compose up -d

db-down:
	docker compose down

migrate-up:
	go run ./cmd/migrate -direction=up

migrate-down:
	go run ./cmd/migrate -direction=down -steps=1

seed:
	go run ./cmd/seed

run:
	go run ./cmd/main.go

test:
	go test -v -race ./...
