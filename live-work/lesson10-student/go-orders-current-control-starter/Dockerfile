FROM golang:1.27.5-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN go test ./...
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/order-service ./cmd/api

FROM golang:1.27.5-alpine AS goose-build

RUN CGO_ENABLED=0 GOBIN=/out go install github.com/pressly/goose/v3/cmd/goose@v3.24.1

FROM alpine:3.22 AS base

RUN addgroup -S app && adduser -S -G app -u 10001 app

USER app

FROM base AS migration

COPY --from=goose-build /out/goose /usr/local/bin/goose
COPY migrations /migrations

ENTRYPOINT ["goose"]

FROM base AS runtime

COPY --from=build /out/order-service /usr/local/bin/order-service

EXPOSE 8080 9090

HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=5 CMD wget -qO- http://127.0.0.1:8080/health >/dev/null || exit 1

ENTRYPOINT ["order-service"]