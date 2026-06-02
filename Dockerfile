# Frontend build
FROM node:20 AS web
WORKDIR /web
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Backend build
FROM golang:1.26 AS gobuild
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server

# Runtime with ffmpeg (jellyfin-ffmpeg for QSV)
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates wget gnupg && \
    wget -O /tmp/ff.deb https://repo.jellyfin.org/files/ffmpeg/debian/latest-6.x/amd64/jellyfin-ffmpeg6_6.0.1-7-bookworm_amd64.deb || \
    apt-get install -y ffmpeg && \
    rm -rf /var/lib/apt/lists/*
ENV PATH="/usr/lib/jellyfin-ffmpeg:${PATH}"
COPY --from=gobuild /out/server /app/server
COPY --from=web /web/dist /app/web/dist
WORKDIR /app
EXPOSE 8080
CMD ["/app/server"]
