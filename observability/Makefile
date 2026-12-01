SELF_DIR := $(dir $(abspath $(lastword $(MAKEFILE_LIST))))
COMPOSE  := docker compose -f $(SELF_DIR)docker-compose.yml
TEMPLATE := $(SELF_DIR)opensearch/index-template.json

.DEFAULT_GOAL := up
.PHONY: up setup opensearch down logs consumer-logs clean

# Full POC stack: OpenSearch + Dashboards + consumer, then index template/index pattern.
up:
	@docker network inspect obs-net >/dev/null 2>&1 || docker network create obs-net
	$(COMPOSE) up -d --wait
	$(MAKE) setup
	@echo "OpenSearch:            http://localhost:9200"
	@echo "OpenSearch Dashboards: http://localhost:5601"
	@echo "Discover -> index pattern: app-logs-*"
	@echo "Consumer logs:         make consumer-logs"

# OpenSearch only (debugging); Dashboards is not started.
opensearch:
	@docker network inspect obs-net >/dev/null 2>&1 || docker network create obs-net
	$(COMPOSE) up -d --wait opensearch

# Idempotent: index template + Dashboards index pattern.
setup:
	@echo "Waiting for OpenSearch..."
	@for i in $$(seq 1 60); do \
		curl -fsS http://localhost:9200/_cluster/health >/dev/null 2>&1 && break; \
		sleep 2; \
	done
	curl -fsS -X PUT http://localhost:9200/_index_template/app-logs \
		-H 'Content-Type: application/json' \
		--data-binary @$(TEMPLATE) >/dev/null
	@echo "Waiting for OpenSearch Dashboards..."
	@for i in $$(seq 1 90); do \
		curl -fsS http://localhost:5601/api/status >/dev/null 2>&1 && break; \
		sleep 2; \
	done
	@if curl -fsS http://localhost:5601/api/saved_objects/index-pattern/app-logs >/dev/null 2>&1; then \
		echo "Index pattern app-logs-* already exists"; \
	else \
		curl -fsS -X POST http://localhost:5601/api/saved_objects/index-pattern/app-logs \
			-H 'osd-xsrf: true' \
			-H 'Content-Type: application/json' \
			--data '{"attributes":{"title":"app-logs-*","timeFieldName":"@timestamp"}}' >/dev/null; \
		echo "Created index pattern app-logs-*"; \
	fi

down:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs -f

consumer-logs:
	$(COMPOSE) logs -f consumer

clean:
	$(COMPOSE) down -v
