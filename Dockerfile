# syntax=docker/dockerfile:1
# Copyright 2026 Google LLC
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     https://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
#
# Multi-stage build: stage `ingest` compiles and runs birdview-ingest to produce
# species.json; stage `test` runs the tests against it; stage `builder` compiles
# the server binary once they pass; the final image
# copies only the static binary and the compiled dataset (tech.twoCommandsOneModule, tech.selfContainedServer, tech.datasetNeverCommitted).
# Each stage copies every package its command imports (tech.containerImageBuilds);
# TestDockerStagesCopyWhatTheyBuild checks that, so a new import needs a COPY here.
#
# Usage:
#   docker build -t birdview .
#   docker run --rm -p 8080:8080 birdview

FROM golang:1.26.9 AS ingest

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY cmd/birdview-ingest ./cmd/birdview-ingest
COPY internal ./internal
COPY data ./data
COPY third_party ./third_party

RUN CGO_ENABLED=0 go build -o /usr/local/bin/birdview-ingest ./cmd/birdview-ingest && \
    mkdir -p /out && \
    birdview-ingest -out /out/species.json && \
    birdview-ingest -world -out /out/world.json

# Stage `test` runs every test but the spec checks against the dataset the
# image will carry, and the server build below depends on it, so a failing
# test stops the deploy (tech.testedBeforeDeploy). The spec checks read git
# history, which a build context lacks; they run on every push and pull
# request instead (tech.checksOnEveryChange). Tests that need Chrome skip here.
#
# To deploy despite failing tests, put an empty SKIP_TESTS file in the build
# context (never commit it). The build log says so.
FROM golang:1.26.9 AS test

WORKDIR /src
COPY . .
COPY --from=ingest /out/species.json web/data/species.json
COPY --from=ingest /out/counties.gob.gz web/data/counties.gob.gz
COPY --from=ingest /out/world.json web/data/world.json
COPY --from=ingest /out/world-admin1.gob.gz web/data/world-admin1.gob.gz

RUN if [ -e SKIP_TESTS ]; then \
      echo '!!! SKIP_TESTS is present: this image was built WITHOUT running the tests (tech.testedBeforeDeploy)'; \
    else \
      go test $(go list ./... | grep -v '/river/check$'); \
    fi && \
    touch /tested

FROM golang:1.26.9 AS builder

WORKDIR /src
# REVISION, the commit being deployed, is written by the deploy and never committed; the wildcard
# lets an image build without it, as a local one does (tech.imageRecordsRevision).
COPY go.mod go.sum REVISION* ./
RUN go mod download

COPY cmd/birdview ./cmd/birdview
COPY internal ./internal
COPY data ./data
COPY web ./web
COPY docs ./docs
# Depend on the test stage, so the server is not built until it has passed.
COPY --from=test /tested /tested

RUN CGO_ENABLED=0 go build -ldflags "-X main.revision=$(cat REVISION 2>/dev/null)" \
      -o /usr/local/bin/birdview ./cmd/birdview

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /usr/local/bin/birdview /usr/local/bin/birdview
COPY --from=ingest  /out/species.json       /data/species.json
# The counties the ingest held apart, read only with -counties (decisions.countiesServedApart).
COPY --from=ingest  /out/counties.gob.gz     /data/counties.gob.gz
# The worldwide dataset and subdivisions, read with -world (decisions.worldwideBehindFlag,
# decisions.worldwideAdmin2OnDemand).
COPY --from=ingest  /out/world.json          /data/world.json
COPY --from=ingest  /out/world-admin1.gob.gz /data/world-admin1.gob.gz
COPY --from=ingest  /src/data/county-presence         /data/county-presence
COPY --from=ingest  /src/data/world-admin2-index.tsv  /data/world-admin2-index.tsv
COPY --from=ingest  /src/data/world-admin2-presence   /data/world-admin2-presence
COPY --from=ingest  /src/data/world-admin2-boundaries /data/world-admin2-boundaries

EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/birdview"]
CMD ["-addr", "0.0.0.0:8080", "-data", "/data/species.json"]
