FROM node:22-alpine AS web-builder
WORKDIR /web
COPY web/package*.json ./
RUN npm ci
COPY web ./
RUN npm run build

FROM golang:1.26-alpine AS go-builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY --from=web-builder /internal/web/dist ./internal/web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/miaasd ./cmd/miaasd

FROM alpine:3.21
RUN apk add --no-cache ca-certificates && adduser -D -u 1000 miaasd \
    && mkdir -p /var/lib/miaasd && chown 1000:1000 /var/lib/miaasd
COPY --from=go-builder /out/miaasd /usr/local/bin/miaasd
USER 1000:1000
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/miaasd"]
CMD ["-mode", "cloud", "-addr", ":8080", "-db", "/var/lib/miaasd/miaasd.db", "-open=false"]
