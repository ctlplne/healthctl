ARG SYFT_IMAGE=anchore/syft:v1.57.2@sha256:e97e20b6e6d1699c60296b66ab337941724f9bd06ac279d893eda89601fc4b2a
FROM node:26-bookworm@sha256:a267362a914c45558402f13d3060af8fabefaee587799f2bb03f688108779f4d AS ui
WORKDIR /ui
COPY web/package*.json ./
RUN npm ci --no-fund --no-audit
COPY web/ ./
COPY internal/clinical/model-guidance.txt internal/clinical/preview.txt /internal/clinical/
COPY PRIVACY.md LICENSE /
COPY docs/use-notice.md /docs/use-notice.md
RUN npm run build

# Web unit tests. Not part of the default build; CI builds this target.
FROM ui AS ui-test
RUN npm run lint && npm test

FROM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY evaluation ./evaluation
# TestTransitionTable checks that this generated diagram matches the code.
COPY docs/state-machine.md docs/clinical-content.md docs/clinical-review-form.md ./docs/
ARG REVISION
RUN if [ -n "$REVISION" ]; then test "${#REVISION}" = 40 && printf %s "$REVISION" | grep -Eq '^[0-9a-f]{40}$' || exit 1; fi \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X github.com/ctlplne/healthctl/internal/buildinfo.revision=$REVISION" -o /app ./cmd/healthctl

FROM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e AS readers
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates poppler-utils tesseract-ocr tesseract-ocr-eng && rm -rf /var/lib/apt/lists/*
FROM server AS archive-build
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /archive ./cmd/healthctl-archive
FROM postgres:16.15-alpine@sha256:721873c34ceb9f8d8fc265984940dc982404c105f19ad51be9fdc5970a6080ea AS hospital-backup
COPY --from=archive-build /archive /usr/local/bin/healthctl-archive
COPY scripts/backup.sh /opt/backup.sh
COPY LICENSE THIRD_PARTY_NOTICES.md /usr/share/licenses/healthctl/
USER postgres
ENTRYPOINT ["/bin/sh","/opt/backup.sh"]

FROM server AS evaluator-build
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X github.com/ctlplne/healthctl/internal/buildinfo.revision=$REVISION" -o /evaluate ./cmd/evaluate

FROM readers AS evaluator
COPY --from=evaluator-build /evaluate /evaluate
USER 65532:65532
ENTRYPOINT ["/evaluate"]

FROM server AS go-notices
COPY scripts/go-notices.sh /go-notices.sh
RUN sh /go-notices.sh /notices /app

# Model-free target for engineering checks. The packaged runtime adds speech.
FROM readers AS core
COPY --from=server /app /app
COPY --from=ui /ui/dist /ui
COPY --from=go-notices /notices /usr/share/licenses/clinical-history/go/
COPY LICENSE THIRD_PARTY_NOTICES.md internal/evidence/starter.json docs/release.md /usr/share/licenses/clinical-history/
COPY --from=ui /ui/node_modules/@fontsource/geist/LICENSE /usr/share/licenses/clinical-history/geist.txt
COPY --from=ui /ui/node_modules/@fontsource/instrument-serif/LICENSE /usr/share/licenses/clinical-history/instrument-serif.txt
COPY --from=ui /ui/node_modules/lucide-react/LICENSE /usr/share/licenses/clinical-history/lucide.txt
COPY --from=ui /ui/node_modules/react/LICENSE /usr/share/licenses/clinical-history/react.txt
COPY --from=ui /ui/node_modules/react-dom/LICENSE /usr/share/licenses/clinical-history/react-dom.txt
COPY --from=ui /ui/node_modules/scheduler/LICENSE /usr/share/licenses/clinical-history/scheduler.txt
RUN dpkg-query -W -f='${Package}\t${Version}\t${source:Package}\t${source:Version}\n' > /usr/share/licenses/clinical-history/debian-sources.tsv
ENV CLINICAL_ASSETS=/ui
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app"]

FROM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e AS speech
RUN apt-get update && apt-get install -y --no-install-recommends cmake g++ make ca-certificates curl
RUN curl -fsSL --retry 3 https://codeload.github.com/ggml-org/whisper.cpp/tar.gz/refs/tags/v1.9.5 -o /tmp/source.tgz && echo "ff1a9053feb509ff9d7729703355541ae9690073a6b1c40eb692c962e0dc1720  /tmp/source.tgz" | sha256sum -c - && mkdir /src && tar -xzf /tmp/source.tgz --strip-components=1 -C /src
RUN cmake -S /src -B /tmp/build -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF -DGGML_NATIVE=OFF -DGGML_OPENMP=OFF -DWHISPER_BUILD_TESTS=OFF && cmake --build /tmp/build --target whisper-cli -j 3
RUN curl -fsSL --retry 3 https://huggingface.co/ggerganov/whisper.cpp/resolve/5359861c739e955e79d9a303bcbc70fb988958b1/ggml-base.en-q5_1.bin -o /model.bin && echo "4baf70dd0d7c4247ba2b81fafd9c01005ac77c2f9ef064e00dcf195d0e2fdd2f  /model.bin" | sha256sum -c -

FROM core AS runtime
COPY --from=speech /tmp/build/bin/whisper-cli /usr/local/bin/whisper-cli
COPY --from=speech /src/LICENSE /usr/share/licenses/clinical-history/whisper-cpp.txt
COPY docs/licenses/whisper-model.txt /usr/share/licenses/clinical-history/whisper-model.txt
COPY --from=speech /model.bin /usr/share/healthctl/whisper.bin

FROM ${SYFT_IMAGE} AS scanner
# A separate build graph for synthetic QA. The speech stage must never
# enter these archives. Scan the actual root filesystem with networking off.
FROM ui AS preview-inventory
COPY --from=scanner /syft /usr/local/bin/syft
COPY scripts/sbom-assets.mjs /sbom-assets.mjs
RUN --network=none --mount=from=core,source=/,target=/scan,ro \
    SYFT_CHECK_FOR_APP_UPDATE=false syft scan dir:/scan --source-name healthctl-preview -o spdx-json=/tmp/packages.json && \
    node /sbom-assets.mjs /tmp/packages.json /app.spdx.json /scan /ui/package-lock.json --without-speech

FROM core AS preview
ARG REVISION
LABEL org.opencontainers.image.revision=$REVISION org.ctlplne.healthctl.profile="synthetic-preview"
COPY --from=preview-inventory /app.spdx.json /usr/share/healthctl/app.spdx.json

FROM ui AS inventory
COPY --from=scanner /syft /usr/local/bin/syft
COPY scripts/sbom-assets.mjs /sbom-assets.mjs
RUN --network=none --mount=from=runtime,source=/,target=/scan,ro \
    SYFT_CHECK_FOR_APP_UPDATE=false syft scan dir:/scan --source-name healthctl -o spdx-json=/tmp/packages.json && \
    node /sbom-assets.mjs /tmp/packages.json /app.spdx.json /scan /ui/package-lock.json

FROM runtime AS application
LABEL org.opencontainers.image.source="https://github.com/ctlplne/healthctl"
COPY --from=inventory /app.spdx.json /usr/share/healthctl/app.spdx.json
