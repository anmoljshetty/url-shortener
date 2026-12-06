# Stage 1: Build a statically linked Go binary.
FROM golang:1.27-alpine AS builder

WORKDIR /app

# Copy dependency manifests first so Docker can cache `go mod download`
# across builds when only application code changes.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# CGO_ENABLED=0 produces a self-contained binary with no C library dependencies,
# allowing it to run inside a minimal Alpine image.
RUN CGO_ENABLED=0 GOOS=linux go build -o /server ./cmd/server

# Stage 2: Minimal runtime image running as a non-root user.
FROM alpine:3.21

RUN apk add --no-cache ca-certificates \
    && addgroup -S appgroup \
    && adduser -S appuser -G appgroup

WORKDIR /app
COPY --from=builder /server /app/server

USER appuser

EXPOSE 8080

CMD ["/app/server"]
