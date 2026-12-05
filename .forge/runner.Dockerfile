# The image every Forge run of this repository runs in: the toolchains its CI workflows set up
# (Go 1.23, Python 3.12, Node 22, Java 17 for `make generate`), psql for the database scripts and
# the Temporal CLI. Every tool is copied from an image, so no RUN line needs a package mirror.
#
# python:3.12-trixie (buildpack-deps) brings Python 3.12, git, make, gcc, curl, bash, coreutils,
# ca-certificates and libpq5, which the copied psql links against.
FROM python:3.12-trixie

LABEL com.forge.harness=mounted

# Go, as CI's setup-go '1.23' (go.mod says go 1.23.0; newer Go adds vet checks `go test` runs).
COPY --from=golang:1.23-bookworm /usr/local/go /usr/local/go

# Node 22 and npm, as CI's setup-node '22'.
COPY --from=node:22-trixie-slim /usr/local/bin/node /usr/local/bin/node
COPY --from=node:22-trixie-slim /usr/local/lib/node_modules/npm /usr/local/lib/node_modules/npm

# Java 17 and the openapi-generator 7.28.0 jar openapitools.json pins. The npm wrapper looks for
# the jar in .tools/openapi-generator/<version>.jar and downloads it from Maven Central otherwise;
# copying it from here first (`cp /opt/openapi-generator/*.jar .tools/openapi-generator/`)
# saves that download.
COPY --from=openapitools/openapi-generator-cli:v7.28.0 /opt/java/openjdk /opt/java/openjdk
COPY --from=openapitools/openapi-generator-cli:v7.28.0 /opt/openapi-generator/modules/openapi-generator-cli/target/openapi-generator-cli.jar /opt/openapi-generator/7.28.0.jar

# psql 16 for database/init/00-roles.sql and database/rls_check.sql, in the Debian layout
# (/usr/lib/postgresql/<major>/bin) Forge puts on a gate's PATH.
COPY --from=postgres:16-trixie /usr/lib/postgresql/16/bin/psql /usr/lib/postgresql/16/bin/pg_isready /usr/lib/postgresql/16/bin/

# The Temporal CLI (a static binary): `temporal server start-dev` for the stack, and
# orchestrator/tests/test_workflow.py, which is skipped wherever `temporal` is not on PATH.
COPY --from=temporalio/temporal:latest /usr/local/bin/temporal /usr/local/bin/temporal

ENV JAVA_HOME=/opt/java/openjdk \
    PATH=/usr/local/go/bin:/home/runner/go/bin:/opt/java/openjdk/bin:/usr/lib/postgresql/16/bin:/usr/local/bin:/usr/local/sbin:/usr/sbin:/usr/bin:/sbin:/bin \
    PIP_DISABLE_PIP_VERSION_CHECK=1

RUN set -eux; \
    ln -s ../lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm; \
    ln -s ../lib/node_modules/npm/bin/npx-cli.js /usr/local/bin/npx; \
    groupadd --gid 1001 runner; \
    useradd --uid 1001 --gid 1001 --create-home --shell /bin/bash runner; \
    mkdir -p /work /pnpm-store; \
    chown runner:runner /work /pnpm-store; \
    go version; \
    node --version; \
    npm --version; \
    java -version; \
    psql --version; \
    pg_isready --version; \
    temporal --version; \
    python3 --version; \
    make --version; \
    git --version

USER runner
WORKDIR /work
