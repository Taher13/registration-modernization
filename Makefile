# registration-modernization: one entry point for the stack and the migration harness.
# Demo environment. Synthetic data. Rule values are invented.
#
#   make up                     build and start the stack (Rails, Go core, facade, mocks, Postgres, Redpanda)
#   make corpus J=ca            write corpus/ca/base.jsonl (deterministic, ~2,000 deals)
#   make baseline-coverage J=ca branch coverage of the rules from the existing specs only
#   make characterize J=ca      golden output, characterization spec and branch coverage from Rails
#   make parity J=ca            Go vs Rails golden output
#   make shadow J=ca            full-stack shadow replay through the facade
#   make duplicate-test J=ca    double delivery plus kill -9 of registration-svc
#   make pii-check J=ca         personal data scan of Go logs, topics, DLQ and shadow tables
#   make demo-check J=ca        characterization check + parity + duplicate-test + pii-check

J ?= ca
override J := $(shell echo $(J) | tr A-Z a-z)

SHELL := /bin/bash
COMPOSE := docker compose
export HOST_UID := $(shell id -u)
export HOST_GID := $(shell id -g)
export COMPOSE_PROJECT_NAME := registration-modernization

# The harness drives docker compose from inside the tools image; it mounts the host's compose
# plugin so both sides compute identical service configs and never recreate each other's containers.
COMPOSE_PLUGIN := $(shell docker info --format '{{range .ClientInfo.Plugins}}{{if eq .Name "compose"}}{{.Path}}{{end}}{{end}}' 2>/dev/null)
DOCKER_GID := $(shell stat -c %g /var/run/docker.sock 2>/dev/null || echo 0)
# Images are tagged by a hash of their inputs, so `make up` rebuilds exactly when the code changed
# and otherwise reuses what is already built.
content_hash = $(shell cd $(CURDIR) && git ls-files -co --exclude-standard $(1) | sort | xargs -r sha256sum | sha256sum | cut -c1-12)
export GO_IMAGE_TAG := $(call content_hash,go-services)
export MOCKS_IMAGE_TAG := $(call content_hash,mock-services)
export RAILS_IMAGE_TAG := $(call content_hash,rails-app/Dockerfile rails-app/Gemfile rails-app/Gemfile.lock)
TOOLS_IMAGE := registration-modernization-tools:$(call content_hash,tools/Dockerfile tools/requirements.txt)
TOOLS := docker run --rm --network host -u $(HOST_UID):$(HOST_GID) --group-add $(DOCKER_GID) \
	-e HOME=/tmp -e HOST_UID -e HOST_GID -e COMPOSE_PROJECT_NAME -e GO_IMAGE_TAG -e MOCKS_IMAGE_TAG -e RAILS_IMAGE_TAG \
	$(if $(COMPOSE_PLUGIN),-v $(COMPOSE_PLUGIN):/usr/local/lib/docker/cli-plugins/docker-compose:ro) \
	-v /var/run/docker.sock:/var/run/docker.sock -v $(CURDIR):$(CURDIR) -w $(CURDIR) $(TOOLS_IMAGE)
RAILS_TEST := $(COMPOSE) run --rm -T -e RAILS_ENV=test rails

.PHONY: help build images tools-image up down logs kafka-ui test rspec go-test corpus baseline-coverage characterize parity \
	shadow duplicate-test pii-check demo-check clean

help:
	@sed -n '2,14p' Makefile | sed 's/^# \{0,1\}//'

build: tools-image
	$(COMPOSE) build

tools-image:
	@docker image inspect $(TOOLS_IMAGE) >/dev/null 2>&1 || docker build -q -t $(TOOLS_IMAGE) tools >/dev/null

images: tools-image
	@docker image inspect registration-modernization-rails:$(RAILS_IMAGE_TAG) >/dev/null 2>&1 || $(COMPOSE) build rails
	@docker image inspect registration-modernization-go:$(GO_IMAGE_TAG) >/dev/null 2>&1 || $(COMPOSE) build registration-svc
	@docker image inspect registration-modernization-mocks:$(MOCKS_IMAGE_TAG) >/dev/null 2>&1 || $(COMPOSE) build mock-dmv

up: images
	@mkdir -p tmp/facade
	$(COMPOSE) up -d --wait

down:
	$(COMPOSE) --profile ui down

logs:
	$(COMPOSE) logs -f --tail=100

kafka-ui:
	$(COMPOSE) --profile ui up -d kafka-ui
	@echo "Kafka UI: http://localhost:8081"

test: rspec go-test

rspec:
	$(RAILS_TEST) sh -c 'bin/rails db:prepare >/dev/null && bundle exec rspec --exclude-pattern "spec/characterization/**/*_spec.rb"'

go-test:
	docker run --rm -u $(HOST_UID):$(HOST_GID) -e HOME=/tmp -e GOCACHE=/tmp/go-cache -e GOMODCACHE=/tmp/go-mod \
		-v $(CURDIR)/go-services:/src -w /src golang:1.23.12-bookworm go test ./...

corpus: tools-image
	$(TOOLS) python tools/gen_deals.py --jurisdiction $(J)

baseline-coverage: images
	$(COMPOSE) up -d --wait postgres
	$(RAILS_TEST) sh -c 'bin/rails db:prepare >/dev/null && BASELINE_JURISDICTION=$(J) \
		BASELINE_COVERAGE_DIR=/repo/tmp/baseline-coverage/$(J) bundle exec rspec -r ./script/baseline_coverage.rb \
		--exclude-pattern "spec/characterization/**/*_spec.rb"'
	@echo "Baseline coverage: tmp/baseline-coverage/$(J)/index.html"

characterize: images
	$(COMPOSE) up -d --wait postgres
	$(RAILS_TEST) sh -c 'bin/rails db:prepare >/dev/null && bundle exec ruby script/characterize.rb $(J)'

parity: images
	$(TOOLS) python tools/harness/parity.py $(J)

shadow: up
	$(TOOLS) python tools/harness/shadow.py $(J)

duplicate-test: up
	$(TOOLS) python tools/harness/duplicate.py $(J)

pii-check: up
	$(TOOLS) python tools/harness/pii_check.py $(J)

demo-check: up
	$(TOOLS) python tools/harness/demo_check.py $(J)

clean: down
	rm -rf tmp/facade
