# SPDX-FileCopyrightText: 2026 Christian Tosta
#
# SPDX-License-Identifier: GPL-3.0-only

# make/engine.mk — Checks for a container engine (podman/docker) and optionally its compose plugin

ifndef BUILD_DIR
-include $(dir $(lastword $(MAKEFILE_LIST)))functions.mk
$(call __abort,1,This file must be included, not called directly.)
endif

ENGINES       ?= docker podman
NEEDS_COMPOSE ?= false
CHECK_TARGETS += check-engine

ENGINE_BIN    ?= $(firstword $(foreach e,$(ENGINES),$(call find_bin,$(e))))
ENGINE_NAME   := $(notdir $(ENGINE_BIN))

.PHONY: check-engine

check-engine:
	@$(call __check,container engine ($(ENGINES)))
	@if [ -z "$(ENGINE_BIN)" ]; then \
		$(call __abort,1,no container engine ($(ENGINES)) found in PATH); \
	fi
	@ENGINE_VER=$$("$(ENGINE_BIN)" --version 2>/dev/null \
		| head -n1 \
		| grep -oE '[0-9]+\.[0-9]+(\.[0-9]+)?' \
		| head -n1); \
	$(call __success,$(ENGINE_NAME) ($${ENGINE_VER:-unknown}))
	@if [ "$(NEEDS_COMPOSE)" = "true" ]; then \
		$(call __check,$(ENGINE_NAME) compose plugin); \
		if COMPOSE_OUT=$$("$(ENGINE_BIN)" compose version 2>&1); then \
			COMPOSE_VER=$$(printf -- "%s\n" "$$COMPOSE_OUT" \
				| head -n1 \
				| grep -oE '[0-9]+\.[0-9]+(\.[0-9]+)?' \
				| head -n1); \
			$(call __success,$(ENGINE_NAME) compose ($${COMPOSE_VER:-available})); \
		else \
			$(call __abort,1,$(ENGINE_NAME) does not have a working compose plugin); \
		fi; \
	fi

