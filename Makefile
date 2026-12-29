.PHONY: build backend-dev frontend-dev deb

build:
	npm --prefix frontend ci --ignore-scripts --no-audit --no-fund
	npm --prefix frontend run build
	mkdir -p dist
	go build -trimpath -o dist/orionf .

deb: build
	sh packaging/build-deb.sh

backend-dev:
	go run .

frontend-dev:
	cd frontend && npm run dev
