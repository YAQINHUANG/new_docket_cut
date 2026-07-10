# Frontend build
FROM node:20 AS web
WORKDIR /web
COPY web/package*.json ./
# 使用国内 npm 镜像（避免代理/网络问题）
RUN npm config set registry https://registry.npmmirror.com && npm ci
COPY web/ ./
RUN npm run build

# Backend build
FROM golang:1.26 AS gobuild
WORKDIR /src
ENV GOPROXY=https://goproxy.cn,direct
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server

# Runtime with ffmpeg（Debian 包为主；可选 jellyfin QSV，失败则回退 apt 且构建必须验证 ffmpeg）
FROM debian:bookworm-slim
# 替换为清华镜像源（避免 Tailscale MagicDNS 网络层拦截 deb.debian.org）
RUN sed -i 's|deb.debian.org|mirrors.tuna.tsinghua.edu.cn|g; s|security.debian.org|mirrors.tuna.tsinghua.edu.cn|g' /etc/apt/sources.list.d/debian.sources 2>/dev/null || \
    sed -i 's|deb.debian.org|mirrors.tuna.tsinghua.edu.cn|g; s|security.debian.org|mirrors.tuna.tsinghua.edu.cn|g' /etc/apt/sources.list 2>/dev/null || true
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends ca-certificates wget; \
    JELLYFIN_OK=0; \
    if wget -q -O /tmp/ff.deb "https://repo.jellyfin.org/files/ffmpeg/debian/latest-7.x/amd64/jellyfin-ffmpeg7_7.1.2-1-bookworm_amd64.deb" \
       && dpkg -i /tmp/ff.deb; then \
      JELLYFIN_OK=1; \
    fi; \
    rm -f /tmp/ff.deb; \
    if [ "$JELLYFIN_OK" = "0" ]; then \
      apt-get install -y --no-install-recommends ffmpeg; \
    fi; \
    export PATH="/usr/lib/jellyfin-ffmpeg:${PATH}"; \
    command -v ffmpeg; \
    ffmpeg -version; \
    rm -rf /var/lib/apt/lists/*
ENV PATH="/usr/lib/jellyfin-ffmpeg:${PATH}"
COPY --from=gobuild /out/server /app/server
COPY --from=web /web/dist /app/web/dist
# v4.0 P1-DOCKER-1: 创建非root用户运行，降低容器逃逸后权限
RUN useradd -M -s /bin/false app && chown -R app:app /app
USER app
WORKDIR /app
EXPOSE 8080
CMD ["/app/server"]
