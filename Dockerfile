# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM node:26-alpine AS frontend-builder
WORKDIR /src/frontend

COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci

COPY frontend/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder
LABEL org.opencontainers.image.source="https://github.com/Nils-witt/Tileserve-GO"
WORKDIR /src

ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=unknown

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
COPY frontend/embed.go ./frontend/embed.go
COPY --from=frontend-builder /src/frontend/dist ./frontend/dist
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -ldflags "-s -w -X nilswitt.dev/tileserve-go/internal/version.Version=${VERSION} -X nilswitt.dev/tileserve-go/internal/version.Commit=${COMMIT}" -o /out/tileserve-go ./cmd/tileserve-go

FROM gcr.io/distroless/static-debian13:nonroot
ENV DATA_ROOT=/data
ENV PORT=80
VOLUME ["/data"]
COPY --from=builder /out/tileserve-go /tileserve-go
EXPOSE 80
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/tileserve-go", "status"]
ENTRYPOINT ["/tileserve-go"]
