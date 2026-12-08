export GOPROXY := off
export GOSUMDB := off
export GOTOOLCHAIN := local
export CGO_ENABLED := 0

# Use the effective user, so sudo selects the system destination even if HOME
# is preserved. BINDIR and DESTDIR can be overridden for packaging/staging.
BINDIR ?= $(if $(filter 0,$(shell id -u)),/usr/local/bin,$(HOME)/.local/bin)
DESTDIR ?=

.PHONY: build build-gl build-utils install utils test vet verify
build: build-gl build-utils

build-gl:
	go build -trimpath -o bin/gl ./cmd/gl

build-utils:
	go build -trimpath -o bin/gl-completion ./cmd/gl-completion
	go build -trimpath -o bin/gl-export-glyph ./cmd/gl-export-glyph
	go build -trimpath -o bin/glyph-migrate ./cmd/glyph-migrate

define install_commands
	@set -eu; \
	install -d "$(DESTDIR)$(BINDIR)"; \
	install_stage=$$(mktemp -d "$(DESTDIR)$(BINDIR)/.glyph-lite-install.XXXXXX"); \
	trap 'rm -rf "$$install_stage"' 0; \
	install -m 0755 $(addprefix bin/,$(1)) "$$install_stage/"; \
	for name in $(1); do \
		mv -f "$$install_stage/$$name" "$(DESTDIR)$(BINDIR)/$$name"; \
	done; \
	printf 'Installed %s in %s\n' "$(1)" "$(DESTDIR)$(BINDIR)"
endef

install: build-gl
	$(call install_commands,gl)

utils: build-utils
	$(call install_commands,gl-export-glyph glyph-migrate gl-completion)

test:
	go test ./...
vet:
	go vet ./...
verify: test vet build
	@test "$$(go list -m all)" = "glyph-lite"
