.PHONY: dev fmt hooks test race check build-win package-win previews e2e-bin

dev:
	go run . --demo

fmt:
	./tools/gofmt -w .

hooks:
	git config --local core.hooksPath .githooks

test:
	CGO_ENABLED=0 go test -count=1 ./...

race:
	CGO_ENABLED=1 go test -race -count=1 ./...

check:
	./tools/gofmt --check .
	go run ./tools/ci version
	go run ./tools/ci notes >/dev/null
	go mod verify
	go vet ./...
	go tool mygo vet .
	CGO_ENABLED=0 go test -count=1 ./...
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags mygo_nowebview ./...
	GOOS=windows GOARCH=arm64 CGO_ENABLED=0 go build -tags mygo_nowebview ./...
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build ./...
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build ./...
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build ./...
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build ./...

build-win:
	./scripts/build-windows.sh

package-win:
	go run ./tools/ci build windows/amd64

previews:
	LITE_CLIP_PREVIEW_DIR=dist/previews CGO_ENABLED=0 go test -run TestExportPreviews -count=1 ./internal/app

e2e-bin:
	mkdir -p dist/e2e
	CGO_ENABLED=0 go build -tags "e2e,e2e_headless,mygo_nowebview" -o dist/e2e/lite-clip-e2e .
