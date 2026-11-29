# Build from repo root: docker build -t jeeves -f apps/jeeves/Dockerfile .
FROM golang:1.25-bookworm AS builder
WORKDIR /app
COPY pkg/ ./pkg/
COPY apps/jeeves/go.mod apps/jeeves/go.sum ./apps/jeeves/
WORKDIR /app/apps/jeeves
RUN go mod download
COPY apps/jeeves/ ./
RUN CGO_ENABLED=0 go build -o /jeeves .

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=builder /jeeves /usr/local/bin/jeeves
WORKDIR /data
ENV HOST=0.0.0.0
ENV PORT=3000
EXPOSE 3000
CMD ["jeeves", "server"]
