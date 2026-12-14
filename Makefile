.PHONY: dev build test lint web server desktop

web:
	pnpm install --frozen-lockfile
	cd apps/web && pnpm build
	rm -rf apps/server/internal/webui/dist/* && cp -r apps/web/dist/. apps/server/internal/webui/dist/ && touch apps/server/internal/webui/dist/.gitkeep

server:
	cd apps/server && go build -trimpath -ldflags "-s -w -X main.version=$$(git describe --tags --always --dirty 2>/dev/null || echo dev)" -o ../../bin/dockduck ./cmd/dockduck

build: web server

# The desktop window (Wails, GTK 4 + WebKitGTK 6). Needs libgtk-4-dev and libwebkitgtk-6.0-dev; not part of `make build`/CI.
desktop: web
	cd apps/server && go vet -tags desktop ./cmd/dockduck-desktop ./internal/desktop && go build -tags desktop -trimpath -ldflags "-s -w -X main.version=$$(git describe --tags --always --dirty 2>/dev/null || echo dev)" -o ../../bin/dockduck-desktop ./cmd/dockduck-desktop

dev:
	@echo "run in two terminals: 'cd apps/server && go run ./cmd/dockduck --dev'  and  'cd apps/web && pnpm dev' (UI on :5173, proxies /api to :8080)"

test:
	cd apps/server && go test ./...
	cd apps/web && pnpm test

lint:
	cd apps/server && go vet ./...
	cd apps/web && pnpm lint
