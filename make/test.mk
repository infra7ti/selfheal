# SPDX-FileCopyrightText: 2026 Christian Tosta
#
# SPDX-License-Identifier: GPL-3.0-only

# make/test.mk — Local integration tests via container compose

ifndef BUILD_DIR
-include $(dir $(lastword $(MAKEFILE_LIST)))functions.mk
$(call __abort,1,This file must be included, not called directly.)
endif

COMPOSE_FILE ?= tests/compose.yml
VENDOR       ?= local
REGISTRY     ?= $(VENDOR)

.PHONY: test

test: NEEDS_COMPOSE := true
test: check
	@$(call __message,Running integration tests ($(COMPOSE_FILE)))
	@test -f "$(COMPOSE_FILE)" || $(call __abort,1,Compose file not found: $(COMPOSE_FILE))
	@HOST_ARCH=$$(uname -m); \
		OCI_ARCH=$$(printf "%s" "$$HOST_ARCH" | sed -e 's/^x86_64$$/amd64/' -e 's/^aarch64$$/arm64/'); \
		TEST_IMAGE="$(REGISTRY)/$(BINARY):latest-$$OCI_ARCH"; \
		if ! "$(ENGINE_BIN)" image inspect "$$TEST_IMAGE" >/dev/null 2>&1; then \
			$(call __abort,1,Image $$TEST_IMAGE not found. Run: make image ARCHS=$$HOST_ARCH LOAD_IMAGE=true); \
		fi; \
		trap 'ARCH="$$OCI_ARCH" "$(ENGINE_BIN)" compose -f "$(COMPOSE_FILE)" down -v --remove-orphans' EXIT; \
		ARCH="$$OCI_ARCH" "$(ENGINE_BIN)" compose -f "$(COMPOSE_FILE)" up --abort-on-container-exit --exit-code-from selfheal
	@$(call __success,Integration tests passed)
