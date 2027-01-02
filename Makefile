.PHONY: build prepare test check-site check-docs check smoke package dmg
APP := dist/DeClaude Science.app
VERSION := $(shell node -p "require('./npm/package.json').version")

prepare:
	swift scripts/icons.swift
	iconutil -c icns .build/DeClaude.iconset -o .build/DeClaude.icns

build: prepare
	@set -eu; \
	mkdir -p dist; stage=$$(mktemp -d dist/.build.XXXXXXXX); \
	trap 'rm -rf "$$stage"' EXIT; \
	app="$$stage/DeClaude Science.app"; mkdir -p "$$app/Contents/MacOS" "$$app/Contents/Resources"; \
	go build -trimpath -o "$$app/Contents/MacOS/DeClaude Science" .; \
	cp .build/DeClaude.icns "$$app/Contents/Resources/"; \
	sed 's/>VERSION</>$(VERSION)</g' scripts/Info.plist > "$$app/Contents/Info.plist"; \
	if xcrun --find actool >/dev/null 2>&1 && xcodebuild -version | awk '/^Xcode / { ok = $$2+0 >= 26 } END { exit !ok }'; then \
		mkdir "$$stage/catalog"; \
		xcrun actool "$(CURDIR)/assets/DeClaude.icon" --compile "$(CURDIR)/$$stage/catalog" --output-format human-readable-text \
			--platform macosx --target-device mac --minimum-deployment-target 13.0 --app-icon DeClaude \
			--output-partial-info-plist "$(CURDIR)/$$stage/catalog/icons.plist"; \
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
	go run ./scripts/publish.go "$$app" "$(APP)"; \
	version=$$("$(APP)/Contents/MacOS/DeClaude Science" --version); \
	echo "$$version"; test "$$version" = "DeClaude Science v$(VERSION)"

test: prepare
	test "$$(go list -m)" = github.com/ZhuYanTech/DeClaude-Science
	test -z "$$(go list -m -f '{{if .Replace}}{{.Path}}{{end}}' all)"
	test -z "$$(gofmt -l *.go internal scripts/publish.go)"
	node --check scripts/package.mjs
	node --check npm/bin/declaude-science.cjs
	node --check internal/shell/adapter.cjs
	node --check internal/shell/routes.cjs
	node --check internal/shell/panel.js
	node --input-type=module --check < internal/shell/language.js
	go test -race -count=1 ./...
	go vet ./...

.build/dmg-tools/.ready: scripts/dmg-requirements.txt
	python3 -m venv .build/dmg-tools
	.build/dmg-tools/bin/python -m pip install --disable-pip-version-check -r $<
	touch $@

dmg: build .build/dmg-tools/.ready
	.build/dmg-tools/bin/python scripts/dmg.py

package: dmg
	node scripts/package.mjs
	DCS_PACKAGE="$(CURDIR)/dist/zhuyan-tech-declaude-science-$(VERSION).tgz" go test -count=1 -run '^TestPackage$$' -v ./internal/update

check-site:
	node --check site/language.js
	node --check site/gallery.js
	node --test scripts/check-site.test.mjs

check-docs: check-site
	node scripts/check-docs.mjs
	node --test scripts/check-docs.test.mjs

check: check-docs test package

smoke: prepare
	DCS_SMOKE=1 go test -run '^TestWorkspace$$' -v -count=1 -timeout=25m .
