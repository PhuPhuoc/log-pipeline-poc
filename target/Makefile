SELF_DIR := $(dir $(abspath $(lastword $(MAKEFILE_LIST))))
APP_DIR  := $(SELF_DIR)app
COMPOSE  := docker compose -f $(SELF_DIR)docker-compose.yml

LOG_INTERVAL    ?= 1s
WARN_INTERVAL   ?= 20s
ERROR_INTERVAL  ?= 30s

.DEFAULT_GOAL := up
.PHONY: run up down logs

# Local dev: print synthetic records to stdout. Fluent Bit is not involved.
# Ctrl-C stops it.
run:
	cd $(APP_DIR) && \
		LOG_INTERVAL='$(LOG_INTERVAL)' \
		WARN_INTERVAL='$(WARN_INTERVAL)' \
		ERROR_INTERVAL='$(ERROR_INTERVAL)' \
		go run .

# Docker: Fluent Bit tails the target app's Docker json log.
# The Docker log path contains the container ID, so resolve it here.
up:
	@docker network inspect obs-net >/dev/null 2>&1 || docker network create obs-net
	LOG_INTERVAL='$(LOG_INTERVAL)' \
	WARN_INTERVAL='$(WARN_INTERVAL)' \
	ERROR_INTERVAL='$(ERROR_INTERVAL)' \
		$(COMPOSE) up -d --build target-app
	@id=$$(docker inspect -f '{{.Id}}' target-app); \
	root=$$(docker info --format '{{.DockerRootDir}}'); \
	path=$$root/containers/$$id/$$id-json.log; \
	LOG_INTERVAL='$(LOG_INTERVAL)' \
	WARN_INTERVAL='$(WARN_INTERVAL)' \
	ERROR_INTERVAL='$(ERROR_INTERVAL)' \
		TARGET_LOG_FILE=$$path TARGET_CONTAINER_ID=$$id \
		$(COMPOSE) up -d --force-recreate fluent-bit; \
	echo "Fluent Bit tailing $$path"; \
	echo "Logs: make logs"

down:
	$(COMPOSE) down

logs:
	docker logs -f fluent-bit
