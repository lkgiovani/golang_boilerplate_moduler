.PHONY: run build tidy migrate migrate-info check-db-password test/unit test/integration test

DB_HOST     ?= localhost
DB_PORT     ?= 5432
DB_NAME     ?= boilerplate
DB_USER     ?= postgres
DB_JDBC_URL  = jdbc:postgresql://$(DB_HOST):$(DB_PORT)/$(DB_NAME)

# Same image as docker-compose.yaml; change both together.
FLYWAY_IMAGE = flyway/flyway:11-alpine@sha256:df06535dfd6559ae5f0628c4761013dfa4ea6a30cf6e34294931d8091f55a18f

# The password is read from DB_PASSWORD in the environment and handed to
# the container by name (-e FLYWAY_PASSWORD), so it never appears in the
# process list or the shell history:  DB_PASSWORD=... make migrate
FLYWAY = docker run --rm --network host \
		-v $(PWD)/migrations:/flyway/sql:ro \
		-e FLYWAY_URL=$(DB_JDBC_URL) \
		-e FLYWAY_USER=$(DB_USER) \
		-e FLYWAY_PASSWORD \
		$(FLYWAY_IMAGE)

run:
	go run ./cmd/api/...

build:
	go build -o bin/api ./cmd/api/...

tidy:
	go mod tidy

test/unit:
	go test -count=1 $$(go list ./... | grep -v /test/integration)

test/integration:
	go test -v -count=1 -timeout 120s ./internal/test/integration/...

test: test/unit test/integration

migrate: check-db-password
	FLYWAY_PASSWORD="$$DB_PASSWORD" $(FLYWAY) migrate

migrate-info: check-db-password
	FLYWAY_PASSWORD="$$DB_PASSWORD" $(FLYWAY) info

check-db-password:
	@test -n "$$DB_PASSWORD" || { echo "DB_PASSWORD is not set"; exit 1; }
