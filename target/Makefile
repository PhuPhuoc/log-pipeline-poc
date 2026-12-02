SELF_DIR   := $(dir $(abspath $(lastword $(MAKEFILE_LIST))))
APP_DIR    := $(SELF_DIR)app
COMPOSE    := docker compose -f $(SELF_DIR)docker-compose.yml
SIDECAR_DIR := $(abspath $(SELF_DIR)../fluent-bit)

LOG_INTERVAL    ?= 1s
WARN_INTERVAL   ?= 30s
ERROR_INTERVAL  ?= 50s

.DEFAULT_GOAL := up
.PHONY: run up down logs

# Local dev: print synthetic records to stdout. No Docker, no Fluent Bit.
# Ctrl-C stops it.
run:
	cd $(APP_DIR) && \
		LOG_INTERVAL='$(LOG_INTERVAL)' \
		WARN_INTERVAL='$(WARN_INTERVAL)' \
		ERROR_INTERVAL='$(ERROR_INTERVAL)' \
		go run .

# Docker: start the target app only. Its Docker json log is tailed by the
# standalone Fluent Bit sidecar.
up:
	LOG_INTERVAL='$(LOG_INTERVAL)' \
	WARN_INTERVAL='$(WARN_INTERVAL)' \
	ERROR_INTERVAL='$(ERROR_INTERVAL)' \
		$(COMPOSE) up -d --build target-app
	@echo "Target app started: docker logs -f target-app"
	@echo "Tail it with the sidecar:"
	@echo "  cd $(SIDECAR_DIR) && make run CONTAINER_ID=target-app PREFIX='Workflow failed'"

down:
	$(COMPOSE) down

logs:
	docker logs -f target-app
