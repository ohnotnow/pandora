# syntax=docker/dockerfile:1

# Build a static binary
# golang:1.27 - pinned 2026-12-13 (Go 1.27.5)
# refresh: docker buildx imagetools inspect golang:1.27 --format '{{json .Manifest.Digest}}'
FROM golang:1.27@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /pandora .

# Run it on a minimal image (includes CA certificates, runs as non-root)
# distroless/static-debian12:nonroot - pinned 2026-12-13
# refresh: docker buildx imagetools inspect gcr.io/distroless/static-debian12:nonroot --format '{{json .Manifest.Digest}}'
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=build /pandora /pandora
ENTRYPOINT ["/pandora"]
