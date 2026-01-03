.PHONY: prepare gen run test lint migrate

prepare:
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
	go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@latest
	go install github.com/pressly/goose/v3/cmd/goose@latest
	go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest
	go mod download
run: 
	docker compose up --build
gen:
	go generate ./...
test:
	go test -v ./...
lint:
	golangci-lint run
migrate:
	@test -n "$(name)" || (echo "usage: make migrate name=my_migration" && exit 1)
	goose -dir internal/postgres/migrations create "$(name)" sql
