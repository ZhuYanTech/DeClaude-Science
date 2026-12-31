.PHONY: build prepare test check smoke
APP := dist/DeClaude Science.app

prepare:
	node scripts/prepare.mjs
	swift scripts/icons.swift
	iconutil -c icns .build/DeClaude.iconset -o .build/DeClaude.icns

build: prepare
	@set -eu; \
	mkdir -p dist; stage=$$(mktemp -d dist/.build.XXXXXXXX); \
	trap 'rm -rf "$$stage"' EXIT; \
	app="$$stage/DeClaude Science.app"; mkdir -p "$$app/Contents/MacOS" "$$app/Contents/Resources"; \
	go build -trimpath -o "$$app/Contents/MacOS/DeClaude Science" .; \
	cp .build/DeClaude.icns "$$app/Contents/Resources/"; \
	cp scripts/Info.plist "$$app/Contents/Info.plist"; \
	if xcrun --find actool >/dev/null 2>&1 && xcodebuild -version | awk '/^Xcode / { ok = $$2+0 >= 26 } END { exit !ok }'; then \
		mkdir "$$stage/catalog"; \
		xcrun actool assets/DeClaude.icon --compile "$$stage/catalog" --output-format human-readable-text \
			--platform macosx --target-device mac --minimum-deployment-target 13.0 --app-icon DeClaude \
			--output-partial-info-plist "$$stage/catalog/icons.plist"; \
		cp "$$stage/catalog/Assets.car" "$$app/Contents/Resources/"; \
		plutil -insert CFBundleIconName -string DeClaude "$$app/Contents/Info.plist"; \
	fi; \
	plutil -lint "$$app/Contents/Info.plist"; \
	iconutil -c iconset "$$app/Contents/Resources/$$(plutil -extract CFBundleIconFile raw "$$app/Contents/Info.plist")" -o "$$stage/check.iconset"; \
	for size in 16 32 128 256 512; do \
		test -s "$$stage/check.iconset/icon_$${size}x$${size}.png"; \
		test -s "$$stage/check.iconset/icon_$${size}x$${size}@2x.png"; \
	done; \
	codesign --force --sign - "$$app"; \
	codesign --verify --deep --strict "$$app"; \
	go run github.com/ZhuYanTech/CS-Manager/internal/macpublish "$$app" "$(APP)"; \
	"$(APP)/Contents/MacOS/DeClaude Science" --version

test: prepare
	test -z "$$(gofmt -l *.go internal)"
	node --check scripts/prepare.mjs
	node --check internal/shell/panel.js
	go test -race -count=1 ./...
	go vet ./...

check: test build

smoke: prepare
	DCS_SMOKE=1 go test -run '^TestWorkspace$$' -v -count=1 -timeout=25m .
