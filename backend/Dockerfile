# syntax=docker/dockerfile:1
FROM golang:1.23-alpine AS build
ARG TARGETOS=linux
ARG TARGETARCH=amd64
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/netscope-backend ./cmd/server

FROM alpine:3.21
ARG NETSCOPE_UID=10001
ARG NETSCOPE_GID=10001
RUN apk add --no-cache ca-certificates wget \
    && addgroup -S -g "$NETSCOPE_GID" netscope \
    && adduser -S -D -H -u "$NETSCOPE_UID" -G netscope -s /sbin/nologin netscope \
    && mkdir -p /data/bodies \
    && chown -R netscope:netscope /data
COPY --from=build --chmod=0555 /out/netscope-backend /usr/local/bin/netscope-backend
ENV NETSCOPE_DATABASE_PATH=/data/netscope.db \
    NETSCOPE_BODY_PATH=/data/bodies
USER 10001:10001
EXPOSE 9000
VOLUME ["/data"]
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:9000/healthz >/dev/null || exit 1
ENTRYPOINT ["/usr/local/bin/netscope-backend"]
