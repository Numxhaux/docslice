# docslice with what it draws with, to run where no network is allowed:
#   docker build -t docslice .
#   DOCSLICE_IMAGE=docslice docslice grid FILE WORK     (the CLI outside starts each command in a container with --network none)
FROM golang:1.27-bookworm AS build
WORKDIR /src
COPY next ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /docslice ./cmd/docslice

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
        libreoffice-impress libreoffice-calc poppler-utils chromium \
        fonts-noto-cjk fonts-ipafont fonts-ipaexfont fonts-liberation \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /docslice /usr/local/bin/docslice
# the container has no network and runs as the caller, so the browser's own sandbox cannot be set up: it is off
ENV DOCSLICE_BROWSER=chromium \
    DOCSLICE_BROWSER_ARGS="--no-sandbox --disable-dev-shm-usage" \
    HOME=/tmp
ENTRYPOINT ["docslice"]
