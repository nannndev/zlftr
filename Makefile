.PHONY: web-install web-build build dev docker clean

web-install:
	cd web && npm install

web-build:
	cd web && npm run build

build: web-build
	mkdir -p bin
	CGO_ENABLED=0 go build -ldflags="-s -w" -o bin/zlftr ./cmd/zlftr

dev:
	@echo "Jalankan backend Go di terminal 1: go run ./cmd/zlftr"
	@echo "Jalankan frontend Vite di terminal 2: cd web && npm run dev"

docker:
	docker compose -f deploy/docker-compose.yml up --build -d

clean:
	rm -rf bin tmp
