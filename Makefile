.PHONY: dev backend frontend test build

dev:
	cd frontend && npm run dev

backend:
	cd backend && go run ./cmd/api

frontend:
	cd frontend && npm run dev

test:
	cd backend && go test ./...
	cd frontend && npm test -- --run

build:
	cd frontend && npm run build
	cd backend && go build -o bin/lgsm-gui ./cmd/api

