FROM golang:1.25.3-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
ARG BUILD_REVISION=unknown
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X github.com/adcwb/ai-creative-studio/backend/internal/transport/httpapi.BuildRevision=${BUILD_REVISION}" -o /out/server ./cmd/server
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/studio-admin ./cmd/studio-admin

FROM debian:bookworm-slim AS runtime
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates ffmpeg fonts-noto-cjk curl tar \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --gid 10001 studio \
    && useradd --uid 10001 --gid studio --create-home --home-dir /home/studio studio \
    && mkdir -p /app/data && chown -R 10001:10001 /home/studio /app/data \
    && if [ ! -s /etc/machine-id ]; then \
         tr -d '-' < /proc/sys/kernel/random/uuid > /etc/machine-id && chmod 0644 /etc/machine-id; \
       fi \
    && mkdir -p /var/lib/dbus && ln -sf /etc/machine-id /var/lib/dbus/machine-id
RUN set -eux; \
    arch="$(dpkg --print-architecture)"; \
    ver="$(curl -fsSL --max-time 8 https://open.douyin.com/api/douyin/v1/cli/version/ | sed -n 's/.*"latest_version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n1 || true)"; \
    if [ -n "$ver" ]; then \
      pkg="douyin-open-cli-${ver}-linux-${arch}.tar.gz"; \
      base="https://lf-aihub.douyinpic.com/obj/developer/douyin-open-cli"; \
      tmp="$(mktemp -d)"; \
      if curl -fsSL --max-time 25 "$base/SHA256SUMS-$ver" -o "$tmp/SHA256SUMS" && curl -fsSL --max-time 60 "$base/$pkg" -o "$tmp/$pkg"; then \
        (cd "$tmp" && grep "  $pkg\$" SHA256SUMS | sha256sum -c - && tar -xzf "$pkg" && install -m 0755 douyin-open-cli /usr/local/bin/douyin-open-cli) || true; \
      fi; \
      rm -rf "$tmp"; \
    fi
COPY --from=build /out/server /app/server
COPY --from=build /out/worker /app/worker
COPY --from=build /out/studio-admin /app/studio-admin
WORKDIR /app
ENV HTTP_ADDR=0.0.0.0:8080 \
    HOME=/home/studio
USER 10001:10001
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 CMD curl --fail --silent http://127.0.0.1:8080/api/v1/healthz || exit 1
ENTRYPOINT ["/app/server"]
