# SPDX-FileCopyrightText: 2026 Christian Tosta
#
# SPDX-License-Identifier: GPL-3.0-only

# make/gomodule.mk — Generic Go binary build, install and source tarball

ifndef BUILD_DIR
-include $(dir $(lastword $(MAKEFILE_LIST)))functions.mk
$(call __abort,1,This file must be included, not called directly.)
endif

BINARY         ?= $(notdir $(CURDIR))
GIT_VERSION    := $(shell git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//')
VERSION        ?= $(if $(GIT_VERSION),$(GIT_VERSION),0.1.0)

DIST_DIR       ?= dist

GO             ?= go
STATIC         ?= false
GOFLAGS        ?= -trimpath
LDFLAGS        ?= -s -w -X main.version=$(VERSION)
STATIC_LDFLAGS ?= $(LDFLAGS) -extldflags '-static'

PREFIX         ?= /usr/local
BINDIR         ?= $(PREFIX)/bin
MANDIR         ?= $(PREFIX)/share/man/man1
MANPAGE        ?= man/man1/$(BINARY).1

GO_SRC_FILES   := go.mod $(wildcard go.sum) $(wildcard *.go)

.PHONY: go-build go-build-static go-install go-uninstall go-dist-src

go-build:
	@mkdir -p $(BUILD_DIR)
	$(GO) mod tidy
	$(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(BINARY) .

go-build-static:
	@mkdir -p $(BUILD_DIR)
	$(GO) mod tidy
	CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags "$(STATIC_LDFLAGS)" -o $(BUILD_DIR)/$(BINARY) .

go-install: $(if $(filter true,$(STATIC)),go-build-static,go-build)
	install -d $(DESTDIR)$(BINDIR)
	install -m 0755 $(BUILD_DIR)/$(BINARY) $(DESTDIR)$(BINDIR)/$(BINARY)
	@if [ -f "$(MANPAGE)" ]; then \
		install -d $(DESTDIR)$(MANDIR); \
		install -m 0644 $(MANPAGE) $(DESTDIR)$(MANDIR)/$(notdir $(MANPAGE)); \
	fi

go-uninstall:
	rm -f $(DESTDIR)$(BINDIR)/$(BINARY) $(DESTDIR)$(MANDIR)/$(notdir $(MANPAGE))
