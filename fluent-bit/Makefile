SELF_DIR := $(dir $(abspath $(lastword $(MAKEFILE_LIST))))

# Pinned Fluent Bit image. The config is checked against this tag.
IMAGE           ?= fluent/fluent-bit:5.2.1
NETWORK         ?= obs-net
OPENSEARCH_HOST ?= opensearch
OPENSEARCH_PORT ?= 9200
INDEX           ?= app-logs
APP_NAME        ?= target-app
HOST_NAME       ?= $(shell hostname)
READ_FROM_HEAD  ?= false
# PRINT_RECORDS=true prints every collected record via stdout; false hides it.
PRINT_RECORDS   ?= true
# FRESH_TAIL=true drops the saved tail DB before starting, so only new logs are read.
FRESH_TAIL      ?= false
# DETACH=true runs the sidecar in the background; follow it with `make logs`.
DETACH          ?= false

# Required for `make run`:
#   CONTAINER_ID  container ID or name whose Docker json log will be tailed
#   PREFIX        literal text to keep (case-insensitive, anywhere in the line)
CONTAINER_ID ?=
PREFIX       ?=

export CONTAINER_ID PREFIX IMAGE NETWORK OPENSEARCH_HOST OPENSEARCH_PORT
export INDEX APP_NAME HOST_NAME READ_FROM_HEAD PRINT_RECORDS FRESH_TAIL DETACH

.DEFAULT_GOAL := help
.PHONY: run logs stop clean help

# Foreground sidecar by default: Ctrl-C stops it. With DETACH=true it starts
# with docker run -d and returns; use `make logs` to follow it. The sidecar
# mounts the target container's Docker log directory read-only and keeps its
# own tail DB under data/<container-id>/.
run:
	@$(SELF_DIR)scripts/sidecar.sh run

# Follow a background sidecar's container log. Ctrl-C stops following only.
logs:
	@$(SELF_DIR)scripts/sidecar.sh logs

# Stop a sidecar started from this repo (also cleans up a stale container).
stop:
	@$(SELF_DIR)scripts/sidecar.sh stop

# Stop and delete this target's tail DB so the next run starts fresh.
clean:
	@$(SELF_DIR)scripts/sidecar.sh clean

help:
	@echo "Fluent Bit Docker log sidecar"
	@echo
	@echo "  make run CONTAINER_ID=<id-or-name> PREFIX='[warning] test failed'"
	@echo "  make run ... PRINT_RECORDS=false   # hide collected records"
	@echo "  make run ... FRESH_TAIL=true       # start at current log end"
	@echo "  make run ... DETACH=true           # run in background, return immediately"
	@echo "  make logs CONTAINER_ID=<id-or-name> # follow a background sidecar"
	@echo "  make stop CONTAINER_ID=<id-or-name>"
	@echo "  make clean CONTAINER_ID=<id-or-name>"
	@echo
	@echo "PREFIX is a literal, case-insensitive match anywhere in the raw log line."
	@echo "Both [warning] test failed and [WARNING] test failed match; [warning] app slow does not."
	@echo
	@echo "The target container must be running and use the json-file logging driver."
	@echo "The log directory is bind-mounted by the Docker daemon; this repo's conf"
	@echo "and data paths must be visible to the same daemon (a local daemon here)."
	@echo
	@echo "Records should consistently start with an RFC3339 timestamp or a [LEVEL]"
	@echo "tag; mixing both start styles in one stream is not supported by the"
	@echo "multiline state machine."
	@echo
	@echo "Optional: NETWORK=obs-net OPENSEARCH_HOST=opensearch OPENSEARCH_PORT=9200"
	@echo "          INDEX=app-logs APP_NAME=target-app HOST_NAME=$(HOST_NAME)"
	@echo "          READ_FROM_HEAD=false PRINT_RECORDS=true FRESH_TAIL=false"
