# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY api /src/api
COPY web ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./internal/webui/dist
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/sorraa ./cmd/sorraa

FROM alpine:3
# ffmpeg carries ffprobe, which reads the streams of the files (ADR 0046).
RUN apk add --no-cache ca-certificates tzdata su-exec ffmpeg \
 && adduser -D -u 1000 sorraa
COPY --from=build /out/sorraa /usr/local/bin/sorraa
COPY --chmod=755 deploy/entrypoint.sh /entrypoint.sh
ENV SORRAA_LISTEN=0.0.0.0:8787 \
    SORRAA_DATA_DIR=/data \
    SORRAA_ALLOW_REMOTE=true \
    PUID=1000 PGID=1000
VOLUME /data
EXPOSE 8787
ENTRYPOINT ["/entrypoint.sh"]
