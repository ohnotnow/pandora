# syntax=docker/dockerfile:1

# Build a static binary
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /pandora .

# Run it on a minimal image (includes CA certificates, runs as non-root)
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /pandora /pandora
ENTRYPOINT ["/pandora"]
