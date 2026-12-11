.PHONY: web build build-windows test dev clean

web:
	cd web && npm run build

build: web
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/miaasd ./cmd/miaasd

build-windows: web
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/miaasd-windows-amd64.exe ./cmd/miaasd

build-all: build build-windows

test:
	go test ./...

dev-api:
	go run ./cmd/miaasd -addr :8080 -db ./data/miaasd.db -open=false

clean:
	rm -rf dist internal/web/dist/*
	touch internal/web/dist/.gitkeep
