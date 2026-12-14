# syntax=docker/dockerfile:1.7

# NOTE: This assumes you are running the build from the root, e.g.:
#       docker build -f ./services/deck/Dockerfile -t osutitanic/deck .

# Keep this first so dependabot can pin and update the ffmpeg image digest
FROM ghcr.io/osutitanic/ffmpeg:trixie AS ffmpeg

FROM --platform=$BUILDPLATFORM golang:1.27.1-trixie AS builder

ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT

RUN apt-get update && \
    apt-get install -y --no-install-recommends \
        gcc \
    crossbuild-essential-arm64 && \
    rm -rf /var/lib/apt/lists/*

RUN groupadd --gid 10001 sailor && \
    useradd --uid 10001 --gid sailor --create-home --shell /usr/sbin/nologin sailor && \
    mkdir -p /out/data

WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY internal ./internal
COPY services/deck ./services/deck

# This shit is a hot mess to look at, but I don't care because it works

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    # Figure out which cross-compiler to use
    case "$TARGETARCH/$TARGETVARIANT" in \
        amd64/) \
    CC="gcc"; \
            NATIVE_ARCH="linux-x64"; \
            STRIP="strip" \
            ;; \
        arm64/) \
    CC="aarch64-linux-gnu-gcc"; \
            NATIVE_ARCH="linux-arm64"; \
            STRIP="aarch64-linux-gnu-strip" \
    ;; \
        *) \
            echo "Unsupported target: $TARGETARCH/$TARGETVARIANT" >&2; \
            exit 1 \
            ;; \
    esac && \
    # Build the binary with those settings
    CGO_ENABLED=1 \
    CC="$CC" \
    GOOS="$TARGETOS" \
    GOARCH="$TARGETARCH" \
    go build \
        -tags=pppp \
        -trimpath \
        -ldflags="-s -w" \
        -o /out/deck \
        ./services/deck/cmd/api && \
    # Build done -> copy the pp++ .so file so that we can use it later
    mkdir -p /out/lib && \
    PPPP_MODULE="$(go list -m -f '{{.Dir}}' github.com/7mochi/pppp/go)" && \
    NATIVE_LIBRARY="$PPPP_MODULE/native/$NATIVE_ARCH/libpppp_c.so" && \
    if [ ! -f "$NATIVE_LIBRARY" ]; then \
        echo "libpppp_c.so not found for $NATIVE_ARCH" >&2; \
        exit 1; \
    fi && \
    cp "$NATIVE_LIBRARY" /out/lib/libpppp_c.so && \
    "$STRIP" --strip-unneeded /out/lib/libpppp_c.so

FROM gcr.io/distroless/cc-debian13:latest AS runtime

COPY --from=builder /etc/passwd /etc/passwd
COPY --from=builder /etc/group /etc/group
COPY --from=builder --chown=10001:10001 /home/sailor /home/sailor

ENV HOME=/home/sailor

WORKDIR /app
COPY --from=builder --chown=10001:10001 /out/data /app/.data
COPY --from=builder /out/deck /app/deck
COPY --from=builder /out/lib/libpppp_c.so /app/lib/libpppp_c.so
COPY --from=ffmpeg /usr/bin/ /usr/bin/
COPY --from=ffmpeg /usr/share/ffmpeg/version /usr/share/ffmpeg/version

ENV LD_LIBRARY_PATH=/app/lib

VOLUME ["/app/.data"]
USER sailor:sailor

ENTRYPOINT ["/app/deck"]
