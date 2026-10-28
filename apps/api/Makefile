.PHONY: test migrate seed up

ROOT := $(abspath $(dir $(lastword $(MAKEFILE_LIST)))/../..)

test:
	go test ./...

migrate:
	go run ./cmd/migrate

seed:
	go run ./cmd/seed

up:
	docker compose -f "$(ROOT)/deploy/docker-compose.yml" up -d --build
