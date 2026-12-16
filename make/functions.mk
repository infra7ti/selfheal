# SPDX-FileCopyrightText: 2026 Christian Tosta
#
# SPDX-License-Identifier: GPL-3.0-only

# make/functions.mk — Common functions and status helpers for Makefile recipes

# Enabled by default unless NO_COLOR is set or FORCE_COLOR=0
_USE_COLOR := $(if $(NO_COLOR),,$(if $(filter 0 false off,$(FORCE_COLOR)),,1))

ifeq ($(_USE_COLOR),1)
  _C_RESET  := \x1b[0m
  _C_BOLD   := \x1b[1m
  _C_GREEN  := \x1b[32m
  _C_YELLOW := \x1b[33m
  _C_RED    := \x1b[31m
  _C_CYAN   := \x1b[36m
  _C_BLUE   := \x1b[34m
  _C_PURPLE := \x1b[35m
else
  _C_RESET  :=
  _C_BOLD   :=
  _C_GREEN  :=
  _C_YELLOW :=
  _C_RED    :=
  _C_CYAN   :=
endif

define __message
printf -- " ❱ %s\n" "$(1)"
endef

define __action
printf -- " $(if $(2),❱,╌) %s …" "$(1)"
endef

define __check
printf -- " ╌ Checking for $(_C_BOLD)%s$(_C_RESET) …" "$(1)"
endef

define __notice
printf -- "$(_C_CYAN) ▪ %s$(_C_RESET)\n" "$(1)"
endef

define __debug
printf -- "$(_C_PURPLE) ❖ %s$(_C_RESET)\n" "$(1)"
endef

define __warning
printf -- "$(_C_YELLOW) ✱ %s$(_C_RESET)\n" "$(1)" >&2
endef

define __error
printf -- "$(_C_RED) ✖ %s$(_C_RESET)\n" "$(1)" >&2
endef

define __success
printf -- "$(_C_GREEN) %s ✔$(_C_RESET)\n" "$(1)"
endef

define __failure
printf -- "$(_C_RED) %s ✗$(_C_RESET)\n" "$(1)" >&2
endef

define __abort
{ printf -- "$(_C_RED) ▲ %s$(_C_RESET)\n" "$(2)" >&2; exit $(1); }
endef

# Returns binary path (empty if not found), without printing status output
define find_bin
$(shell command -v $(1) 2>/dev/null || ([ -x "$(HOME)/.local/bin/$(1)" ] && echo "$(HOME)/.local/bin/$(1)"))
endef
