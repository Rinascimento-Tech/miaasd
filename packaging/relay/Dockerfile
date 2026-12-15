FROM golang:1.26-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/miaasd-relay ./cmd/miaasd-relay
COPY internal/bridge ./internal/bridge
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/miaasd-relay ./cmd/miaasd-relay

FROM alpine:3.21
RUN apk add --no-cache ca-certificates && adduser -D -u 1000 miaasd \
    && mkdir -p /var/lib/miaasd-relay && chown 1000:1000 /var/lib/miaasd-relay
COPY --from=builder /out/miaasd-relay /usr/local/bin/miaasd-relay
USER 1000:1000
EXPOSE 8443
ENTRYPOINT ["/usr/local/bin/miaasd-relay"]
