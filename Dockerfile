# bidfind — container image.
#
# The same file serves both engines: build and run it with Docker
# or with Podman, no changes needed.
#
#   docker build -t bidfind .
#   docker run --rm bidfind status
#
#   podman build -t bidfind .
#   podman run --rm bidfind status
#
# No secrets, no keys, and no model are baked into this image: it is
# just the compiled bidfind binary plus CA certificates (so `sync`
# can fetch the LaPAC listing over HTTPS). It does not download a
# model and does not require Ollama or any local AI backend at
# runtime — AI runs rules-based by default, as in the native build.
#
# Live data: the binary looks for its default live store at
# data/live-bids.json next to itself, i.e. /data/live-bids.json
# here. Mount a volume there and point BIDFIND_DATA at it to keep
# a live store across runs:
#
#   docker run --rm -v bidfind-data:/data \
#     -e BIDFIND_DATA=/data/live-bids.json bidfind status
#
# Without a volume the container runs in sample-data mode, exactly
# like the native binary with no live store next to it.

# ---- build stage: compile the static binary ----
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/bidfind .
# Empty data dir for the final image (owned by the runtime user below),
# so the live store, sync state, and sync log have a writable home.
RUN mkdir -p /out/data && chown 65534:65534 /out/data

# ---- final stage: minimal image, binary + CA certs only ----
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build --chown=65534:65534 /out/bidfind /bidfind
COPY --from=build --chown=65534:65534 /out/data /data
USER 65534:65534
WORKDIR /data
ENTRYPOINT ["/bidfind"]
CMD ["status"]
