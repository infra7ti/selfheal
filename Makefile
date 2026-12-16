# @file Makefile
# @brief Builds, installs and packs selfheal
# SPDX-FileCopyrightText: 2026 Christian Tosta
# SPDX-License-Identifier: GPL-3.0-only

SHELL         := /bin/bash
CHECK_TARGETS :=

# Project metadata
BINARY        ?= selfheal

# Global directories (must be defined BEFORE includes)
ROOT_DIR      := $(patsubst %/,%,$(dir $(abspath $(firstword $(MAKEFILE_LIST)))))
BUILD_DIR     ?= build
CACHE_DIR     ?= .cache
DIST_DIR      ?= dist
MELANGE_DIR   ?= .packaging/wolfi
RECIPES_DIR   ?= .packaging/container

# Files included in the source tarball
SRC_FILES := \
	$(GO_SRC_FILES) \
	Makefile \
	README.md \
	LICENSE.md \
	SECURITY.md \
	REUSE.toml \
	$(wildcard LICENSES/*) \
	$(wildcard man/*) \
	$(wildcard make/*.mk) \
	$(wildcard internal/selfheal/*.go) \
	$(wildcard locales/*) \
	$(wildcard .packaging/**/*)

# Default target
all: clean build

INCLUDE_FILES := \
	make/functions.mk \
	make/engine.mk \
	make/gomodule.mk \
	make/melange.mk \
	make/apko-build.mk \
	make/apko-publish.mk \
	make/test.mk

-include $(INCLUDE_FILES)

SRC_PKG_NAME := $(BINARY)-$(VERSION)-src
SRC_ARCHIVE  := $(DIST_DIR)/$(SRC_PKG_NAME).tar.gz

.PHONY: _check-msg _check-deps check all build package image publish install uninstall dist-src clean distclean help

# ==============================================================================
# Environment validation
# ==============================================================================

_check-msg:
	@$(call __message,Checking for dependencies:)

_check-deps: _check-msg $(CHECK_TARGETS)

check: _check-deps

# ==============================================================================
# Main lifecycle (Aggregator targets)
# ==============================================================================

STATIC ?= false
build: $(if $(filter true,$(STATIC)),go-build-static,go-build)

package: check apk-build-$(BINARY)

image: ARCHS ?= x86_64,aarch64
image: package apko-build-$(BINARY)

publish: ARCHS := x86_64,aarch64
publish: package apko-publish-$(BINARY)

install: go-install

uninstall: go-uninstall

dist-src:
	@mkdir -p $(DIST_DIR)
	@stage_dir=$$(mktemp -d) && \
		trap 'rm -rf "$$stage_dir"' EXIT && \
		pkg_root="$$stage_dir/$(SRC_PKG_NAME)" && \
		mkdir -p "$$pkg_root" && \
		for f in $(SRC_FILES); do \
			if [ -f "$$f" ]; then \
				mkdir -p "$$pkg_root/$$(dirname "$$f")" && \
				cp -p "$$f" "$$pkg_root/$$f"; \
			fi; \
		done && \
		tar -czf $(SRC_ARCHIVE) -C "$$stage_dir" "$(SRC_PKG_NAME)"
	@$(call __notice, Source tarball generated: $(SRC_ARCHIVE))

# ==============================================================================
# Cleanup and help
# ==============================================================================

clean:
	rm -rf $(BUILD_DIR) $(DIST_DIR)

distclean: clean
	rm -rf $(CACHE_DIR)

help:
	@echo "Available targets:"
	@echo "  make check        - Check environment dependencies (container engine)"
	@echo "  make build        - Tidy modules and build $(BUILD_DIR)/$(BINARY)"
	@echo "  make package      - Build static binary and generate .apk package"
	@echo "  make image        - Build .apk package and OCI image (use LOAD_IMAGE=true to load)"
	@echo "  make test         - Build OCI image and run integration tests via compose"
	@echo "  make publish      - Publish multi-arch OCI image"
	@echo "  make install      - Build and install binary and manpage to $(PREFIX)"
	@echo "  make uninstall    - Remove installed binary and manpage"
	@echo "  make dist-src     - Create compressed source tarball at $(SRC_ARCHIVE)"
	@echo "  make clean        - Remove $(BUILD_DIR) and $(DIST_DIR) directories"
	@echo "  make distclean    - Also remove cache directory at $(CACHE_DIR)"

# Prevent GNU Make from trying to rebuild the Makefiles themselves
Makefile $(INCLUDE_FILES): ;
