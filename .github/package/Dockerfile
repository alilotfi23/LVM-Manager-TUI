FROM debian:trixie-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends lvm2 util-linux \
    && rm -rf /var/lib/apt/lists/*

COPY lvmtui /usr/local/bin/lvmtui

LABEL org.opencontainers.image.description="Terminal UI for Linux LVM management" \
      org.opencontainers.image.licenses="MIT"

ENTRYPOINT ["/usr/local/bin/lvmtui"]
