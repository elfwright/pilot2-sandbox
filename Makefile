# `make generate` rebuilds every generated folder from api/openapi.yaml and schemas/.
# It installs its own pinned tools under .tools/ and needs only java (17+), go, python3,
# node/npx and make. The codegen check runs it and fails on any diff, so commit what it writes.

SHELL := /bin/bash
.SHELLFLAGS := -euo pipefail -c

TOOLS := $(CURDIR)/.tools

# The npm wrapper; the generator jar's own version is pinned in openapitools.json.
OPENAPI_GENERATOR_CLI := @openapitools/openapi-generator-cli@2.44.0
GO_JSONSCHEMA_VERSION := v0.21.0
GO_JSONSCHEMA := $(TOOLS)/go-jsonschema-$(GO_JSONSCHEMA_VERSION)/go-jsonschema
VENV := $(TOOLS)/venv
DATAMODEL_CODEGEN := $(VENV)/bin/datamodel-codegen

# openapi <generator>,<output dir>,<options>: the generator reads <dir>/.openapi-generator-ignore,
# so each output starts from its ignore file in api/ (no docs, tests or CI files).
define openapi
mkdir -p $(2) && cp api/$(1).openapi-generator-ignore $(2)/.openapi-generator-ignore
npx --yes $(OPENAPI_GENERATOR_CLI) generate -i api/openapi.yaml -g $(1) -o $(2) $(3)
endef

.PHONY: generate tools

generate: tools
	rm -rf backend/internal/models sdks/python sdks/typescript orchestrator/models
	$(call openapi,go,backend/internal/models,--package-name models)
	$(call openapi,python,sdks/python,--package-name sandbox_client)
	$(call openapi,typescript-fetch,sdks/typescript,)
	$(GO_JSONSCHEMA) --package models --struct-name-from-title --tags json \
	  --capitalization ID --output backend/internal/models/schemas_gen.go schemas/*.json
	gofmt -w backend/internal/models
	$(DATAMODEL_CODEGEN) --input schemas --input-file-type jsonschema \
	  --output orchestrator/models --output-model-type pydantic_v2.BaseModel \
	  --target-python-version 3.12 --formatters black isort --disable-timestamp \
	  --use-title-as-name --use-standard-collections --use-union-operator --field-constraints

tools: $(GO_JSONSCHEMA) $(VENV)/.installed

$(GO_JSONSCHEMA):
	GOBIN=$(dir $@) go install github.com/atombender/go-jsonschema@$(GO_JSONSCHEMA_VERSION)

$(VENV)/.installed: requirements-codegen.txt
	[ -x $(VENV)/bin/pip ] || python3 -m venv $(VENV)
	$(VENV)/bin/pip install --disable-pip-version-check -q -r requirements-codegen.txt
	touch $@
