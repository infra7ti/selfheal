# SPDX-FileCopyrightText: 2026 Christian Tosta
#
# SPDX-License-Identifier: GPL-3.0-only

# make/melange.mk — Local APK package build via melange

ifndef BUILD_DIR
-include $(dir $(lastword $(MAKEFILE_LIST)))functions.mk
$(call __abort,1,This file must be included, not called directly.)
endif

SHELL              := /bin/bash

MELANGE_IMAGE      ?= cgr.dev/chainguard/melange:latest
MELANGE_KEY        ?= $(BUILD_DIR)/pki/melange.rsa
MELANGE_PUB_KEY     = $(MELANGE_KEY).pub

MELANGE_WORK_DIR   ?= $(BUILD_DIR)/melange
PACKAGES_DIR       ?= $(BUILD_DIR)/packages
MELANGE_CACHE_DIR  ?= $(CACHE_DIR)/melange
ARCHS              ?= $(shell uname -m)

VERSION            ?=
VARS_FILE          ?=

$(MELANGE_KEY):
	@$(call __message,Generating melange signing keypair -> $(MELANGE_KEY))
	@test -n "$(ENGINE_BIN)" || $(call __abort,1,ENGINE_BIN is not set)
	@mkdir -p "$(dir $(MELANGE_KEY))"
	@chmod 700 "$(dir $(MELANGE_KEY))"
	@set -o pipefail; \
		"$(ENGINE_BIN)" run --rm \
			-v "$(CURDIR):/work:Z" \
			-w /work \
			"$(MELANGE_IMAGE)" keygen "$(MELANGE_KEY)" 2>&1 \
		| awk -v c_p="$(_C_PURPLE)" -v c_r="$(_C_RESET)" '{ printf "%s ❖ %s%s\n", c_p, $$0, c_r }'
	@$(call __success,Generated $(MELANGE_KEY) and $(MELANGE_PUB_KEY))

apk-build-%: RESOLVED_CONFIG = $(MELANGE_WORK_DIR)/$*.yaml
apk-build-%: $(MELANGE_KEY)
	@$(call __message,Building APK $* ($(ARCHS)) 🢂 $(PACKAGES_DIR))
	@test -n "$(ENGINE_BIN)" || $(call __abort,1,ENGINE_BIN is not set)
	@test -f "$(MELANGE_DIR)/$*.yaml" || $(call __abort,1,Config not found: $(MELANGE_DIR)/$*.yaml)
	@mkdir -p "$(PACKAGES_DIR)" "$(MELANGE_CACHE_DIR)" "$(MELANGE_WORK_DIR)"
	@sed -e 's|__VERSION__|$(VERSION)|g' "$(MELANGE_DIR)/$*.yaml" > "$(RESOLVED_CONFIG)"
	@set -eo pipefail; \
		IFS=',' read -ra TARGET_ARCHS <<< "$(ARCHS)"; \
		for arch in "$${TARGET_ARCHS[@]}"; do \
			arch=$$(echo "$$arch" | xargs); \
			[ -z "$$arch" ] && continue; \
			$(call __notice,Target architecture: $$arch); \
			"$(ENGINE_BIN)" run --rm --privileged \
				-v "$(CURDIR):/work:Z" \
				-w /work \
				"$(MELANGE_IMAGE)" build "$(RESOLVED_CONFIG)" \
				--arch "$$arch" \
				--source-dir . \
				--signing-key "$(MELANGE_KEY)" \
				--out-dir "$(PACKAGES_DIR)" \
				--cache-dir "$(MELANGE_CACHE_DIR)" \
				$(if $(strip $(VARS_FILE)),--vars-file "$(VARS_FILE)",) 2>&1 \
			| awk -v c_p="$(_C_PURPLE)" -v c_r="$(_C_RESET)" '{ printf "%s ❖ %s%s\n", c_p, $$0, c_r }'; \
		done
	@$(call __success,Built APK package for $* ($(ARCHS)))
