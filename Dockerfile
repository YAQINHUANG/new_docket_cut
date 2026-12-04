FROM node:24-bookworm-slim AS web
WORKDIR /web
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.26.3-bookworm AS gobuild
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -o /out/ ./cmd/server ./cmd/hashpw

FROM debian:trixie-slim
# Debian 的签名软件包索引校验 FFmpeg 和依赖。
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends ffmpeg libmfx-gen1.2 intel-media-va-driver ca-certificates util-linux sqlite3; \
    ffmpeg -hide_banner -encoders > /tmp/encoders; \
    for encoder in libx264 libx265 h264_qsv hevc_qsv aac mjpeg; do \
      grep -Eq "^[[:space:]]+[A-Z.]+[[:space:]]+${encoder}[[:space:]]" /tmp/encoders; \
    done; \
    rm -rf /tmp/encoders /var/lib/apt/lists/*

RUN useradd -u 1000 -M -s /bin/false app
WORKDIR /app
COPY --from=gobuild /out/server /out/hashpw /app/
COPY --from=web /web/dist /app/web/dist
COPY scripts/docker-entrypoint.sh /usr/local/bin/docket-entrypoint
COPY scripts/verify-backup-db.sh /usr/local/bin/docket-verify-backup-db
EXPOSE 8080
HEALTHCHECK --interval=5s --timeout=3s --start-period=30s --retries=3 CMD ["/app/server", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/docket-entrypoint"]
CMD ["/app/server"]
