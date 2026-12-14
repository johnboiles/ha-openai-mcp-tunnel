# BuildKit selects only the target release. Verify the download before unpacking.
ARG TARGETARCH
FROM --platform=$BUILDPLATFORM golang:1.26-alpine@sha256:d8fb4fff81351d1107e8cf6e1e542e556dcb78bb55e70631c65813e4a4e685dd AS builder
WORKDIR /src
COPY go.mod *.go ./
RUN go test -count=1 ./...
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH go build -trimpath -buildvcs=false -ldflags="-s -w" -o /supervisor .

FROM --platform=$BUILDPLATFORM alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2 AS download
WORKDIR /release

FROM download AS runtime-arm64
ADD --checksum=sha256:ce2dd7b6b1a33ec09fdd6ea44879ed86ed1ff7170dc24f3b3ac7f31134e84fff https://github.com/openai/tunnel-client/releases/download/v0.0.23/tunnel-client-runtime-v0.0.23-linux-arm64.zip /release/runtime.zip

FROM download AS runtime-amd64
ADD --checksum=sha256:0283587a666e73943e6c1ecfc650e8b63eafa57aa1bd5a87aa6623d531bc8cbd https://github.com/openai/tunnel-client/releases/download/v0.0.23/tunnel-client-runtime-v0.0.23-linux-amd64.zip /release/runtime.zip

FROM runtime-${TARGETARCH} AS unpack
RUN unzip -q runtime.zip && chmod 0555 tunnel-client-runtime && \
    mkdir licenses && mv LICENSE NOTICE *-licenses.txt *.spdx.json licenses/

FROM scratch
ARG BUILD_ARCH
ARG BUILD_VERSION
LABEL io.hass.type="app" io.hass.version="${BUILD_VERSION}" io.hass.arch="${BUILD_ARCH}"
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /supervisor /supervisor
COPY --from=unpack /release/licenses /licenses
COPY --from=unpack /release/tunnel-client-runtime /tunnel-client-runtime
ENTRYPOINT ["/supervisor"]
