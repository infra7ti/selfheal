// @file internal/selfheal/i18n.go
// @brief Translator hook and locale detection for internal/selfheal package
// SPDX-FileCopyrightText: 2026 Christian Tosta
// SPDX-License-Identifier: GPL-3.0-only

package selfheal

import (
	"os"
	"strings"
	"sync/atomic"
)

var translator atomic.Value

func init() {
	translator.Store(func(msgid string) string { return msgid })
}

// SetTranslator configures the translation lookup function provided by main.
func SetTranslator(fn func(string) string) {
	if fn == nil {
		translator.Store(func(msgid string) string { return msgid })
		return
	}
	translator.Store(fn)
}

func DetectLocale() string {
	for _, key := range []string{"SELFHEAL_LOCALE", "LC_ALL", "LANG"} {
		val := strings.TrimSpace(os.Getenv(key))
		if val == "" || val == "C" || val == "POSIX" {
			continue
		}
		if idx := strings.IndexAny(val, ".@"); idx > 0 {
			val = val[:idx]
		}
		switch {
		case val == "pt_BR" || strings.HasPrefix(val, "pt_BR_"):
			return "pt_BR"
		case val == "en" || strings.HasPrefix(val, "en_"):
			return "en"
		default:
			return "en"
		}
	}
	return "en"
}

func tr(msgid string) string {
	fn, ok := translator.Load().(func(string) string)
	if !ok || fn == nil {
		return msgid
	}
	return fn(msgid)
}
