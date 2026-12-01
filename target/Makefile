SELF_DIR := $(dir $(abspath $(lastword $(MAKEFILE_LIST))))
APP_DIR  := $(SELF_DIR)app
COMPOSE  := docker compose -f $(SELF_DIR)docker-compose.yml

LOG_INTERVAL    ?= 1s
WARN_INTERVAL   ?= 20s
ERROR_INTERVAL  ?= 30s

# Optional: tail an already-running container instead of starting target-app.
# Accepts a container name or ID, e.g.:
#   make up TARGET_APP_ID=my-existing-app
# The container must be running and use the json-file logging driver.
TARGET_APP_ID   ?=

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
# If TARGET_APP_ID is set, tail that existing container instead of starting
# target-app from this compose project.
# The Docker log file is bind-mounted from the host, so this needs a local
# Linux daemon (Docker Desktop keeps the file inside its VM).
up:
	@docker network inspect obs-net >/dev/null 2>&1 || docker network create obs-net
	@set -e; \
	if [ -n '$(TARGET_APP_ID)' ]; then \
		target='$(TARGET_APP_ID)'; \
		id=$$(docker inspect -f '{{.Id}}' "$$target" 2>/dev/null) || { \
			echo "target container not found: $$target" >&2; exit 1; \
		}; \
		driver=$$(docker inspect -f '{{.HostConfig.LogConfig.Type}}' "$$target"); \
		running=$$(docker inspect -f '{{.State.Running}}' "$$target"); \
		path=$$(docker inspect -f '{{.LogPath}}' "$$target"); \
		if [ "$$driver" != "json-file" ]; then \
			echo "target container uses logging driver $$driver, expected json-file" >&2; exit 1; \
		fi; \
		if [ "$$running" != "true" ]; then \
			echo "target container is not running: $$target" >&2; exit 1; \
		fi; \
		if [ ! -f "$$path" ]; then \
			echo "target log file not found: $$path" >&2; exit 1; \
		fi; \
		TARGET_LOG_FILE=$$path TARGET_CONTAINER_ID=$$id \
			$(COMPOSE) up -d --force-recreate --no-deps fluent-bit; \
		echo "Fluent Bit tailing existing container $$target"; \
		echo "Path: $$path"; \
	else \
		LOG_INTERVAL='$(LOG_INTERVAL)' \
		WARN_INTERVAL='$(WARN_INTERVAL)' \
		ERROR_INTERVAL='$(ERROR_INTERVAL)' \
			$(COMPOSE) up -d --build target-app; \
		id=$$(docker inspect -f '{{.Id}}' target-app); \
		path=$$(docker inspect -f '{{.LogPath}}' target-app); \
		if [ -z "$$id" ]; then \
			echo "target-app container not found" >&2; exit 1; \
		fi; \
		if [ ! -f "$$path" ]; then \
			echo "target-app log file not found: $$path" >&2; exit 1; \
		fi; \
		TARGET_LOG_FILE=$$path TARGET_CONTAINER_ID=$$id \
			$(COMPOSE) up -d --force-recreate --no-deps fluent-bit; \
		echo "Fluent Bit tailing $$path"; \
	fi
	@echo "Logs: make logs"

down:
	$(COMPOSE) down

logs:
	docker logs -f fluent-bit
