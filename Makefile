.PHONY: build web run dev test docker up

VERSION ?= 1.0.0

web:
	cd web && npm ci && npm run build

build: web
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o hangar ./cmd/hangar

run: build
	./hangar

dev:
	@echo "Backend: go run ./cmd/hangar  |  Frontend: cd web && npm run dev"
	go run ./cmd/hangar

test:
	go test ./...

docker:
	docker build --build-arg VERSION=$(VERSION) -t hangar:latest .

up:
	docker compose up -d --build

down:
	docker compose down
