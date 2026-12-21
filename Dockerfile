# syntax=docker/dockerfile:1

ARG GO_VERSION=1.26

FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine AS builder

WORKDIR /src

RUN apk add --no-cache make

COPY go.mod go.sum ./
COPY vendor ./vendor

COPY . .

ARG TARGETOS
ARG TARGETARCH
ARG PROJECT_ID=ltsocks
ARG VERSION=dev
ARG COMMIT_SHA=unknown
ARG BUILD_DATE=unknown
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} make build

FROM scratch

COPY --from=builder /src/bin/ltsocks /ltsocks

USER 65532:65532
ENV METRICS_LISTEN=0.0.0.0:9090

LABEL org.opencontainers.image.source="https://github.com/mrlinqu/ltsocks"
LABEL org.opencontainers.image.description="Lightweight SOCKS5 proxy"

EXPOSE 1080/tcp 9090/tcp

ENTRYPOINT ["/ltsocks"]
