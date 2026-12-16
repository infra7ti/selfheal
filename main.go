// @file main.go
// @brief Main entrypoint for selfheal
// SPDX-FileCopyrightText: 2026 Christian Tosta
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bufio"
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"selfheal/internal/selfheal"
)

// Injected at build time via -ldflags "-X main.version=..."
var version = "dev"

//go:embed locales/*.po
var embeddedLocales embed.FS

var (
	catalogMu sync.RWMutex
	catalog   = map[string]string{}
)

func tr(msgid string) string {
	catalogMu.RLock()
	defer catalogMu.RUnlock()
	if translated, ok := catalog[msgid]; ok && translated != "" {
		return translated
	}
	return msgid
}

func loadPOTranslations(locale string) {
	entries, err := fs.Glob(embeddedLocales, "locales/*.po")
	if err != nil {
		return
	}

	target := strings.ToLower(strings.TrimSpace(locale))
	var chosen string
	for _, p := range entries {
		base := strings.TrimSuffix(filepathBase(p), ".po")
		if strings.ToLower(base) == target {
			chosen = p
			break
		}
	}
	if chosen == "" {
		catalogMu.Lock()
		catalog = map[string]string{}
		catalogMu.Unlock()
		return
	}

	raw, err := embeddedLocales.ReadFile(chosen)
	if err != nil {
		return
	}

	parsed := parsePO(string(raw))
	catalogMu.Lock()
	catalog = parsed
	catalogMu.Unlock()
}

func filepathBase(p string) string {
	if i := strings.LastIndexAny(p, "/\\"); i >= 0 {
		return p[i+1:]
	}
	return p
}

func parsePO(content string) map[string]string {
	result := make(map[string]string)
	var msgid, msgstr strings.Builder
	var state string

	flush := func() {
		id := msgid.String()
		str := msgstr.String()
		if id != "" && str != "" {
			result[id] = str
		}
		msgid.Reset()
		msgstr.Reset()
	}

	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "msgid ") {
			flush()
			state = "msgid"
			msgid.WriteString(unquotePO(strings.TrimSpace(strings.TrimPrefix(line, "msgid "))))
			continue
		}
		if strings.HasPrefix(line, "msgstr ") {
			state = "msgstr"
			msgstr.WriteString(unquotePO(strings.TrimSpace(strings.TrimPrefix(line, "msgstr "))))
			continue
		}
		if strings.HasPrefix(line, "\"") {
			switch state {
			case "msgid":
				msgid.WriteString(unquotePO(line))
			case "msgstr":
				msgstr.WriteString(unquotePO(line))
			}
		}
	}
	flush()
	return result
}

func unquotePO(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		inner := s[1 : len(s)-1]
		inner = strings.ReplaceAll(inner, `\"`, `"`)
		inner = strings.ReplaceAll(inner, `\n`, "\n")
		inner = strings.ReplaceAll(inner, `\\`, `\`)
		return inner
	}
	return s
}

func main() {
	for _, arg := range os.Args[1:] {
		if arg == "--version" || arg == "-version" {
			fmt.Printf("selfheal %s\n", version)
			os.Exit(0)
		}
		if arg == "--" {
			break
		}
	}

	selfheal.SetTranslator(tr)
	detectedLocale := selfheal.DetectLocale()
	loadPOTranslations(detectedLocale)

	cfg, err := selfheal.LoadConfig(os.Args[1:], os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "%s: %v\n", tr("configuration error"), err)
		os.Exit(2)
	}

	if cfg.Locale != detectedLocale {
		loadPOTranslations(cfg.Locale)
	}

	if cfg.HealthCheck {
		if err := selfheal.RunHealthCheck(context.Background(), cfg); err != nil {
			fmt.Fprintf(os.Stderr, "unhealthy: %v\n", err)
			os.Exit(1)
		}
		os.Exit(0)
	}

	if len(cfg.Args) > 0 && cfg.Args[0] != "autoheal" && cfg.Args[0] != "selfheal" {
		exitCode := runPassthroughCommand(cfg.Args)
		os.Exit(exitCode)
	}

	logFile, err := setupLogging(cfg.LogFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to configure log file: %v\n", err)
		os.Exit(1)
	}
	if logFile != nil {
		defer func() {
			_ = logFile.Close()
		}()
	}

	if sockPath := cfg.UnixSocketPath(); sockPath != "" {
		if err := validateUnixSocket(sockPath); err != nil {
			log.Printf("unix socket unavailable (%s): %v", sockPath, err)
			os.Exit(1)
		}
	}

	log.Printf("CONTAINER_LABEL=%s", cfg.ContainerLabel)
	log.Printf("START_PERIOD=%s", cfg.StartPeriod)
	log.Printf("INTERVAL=%s", cfg.Interval)
	log.Printf("DEFAULT_STOP_TIMEOUT=%d", cfg.DefaultStopTimeout)
	log.Printf("ONLY_MONITOR_RUNNING=%t", cfg.OnlyMonitorRunning)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	notifier := selfheal.NewNotifier(cfg)
	defer notifier.Close()

	healer, err := selfheal.NewHealer(cfg, notifier)
	if err != nil {
		log.Printf("failed to initialize selfheal: %v", err)
		os.Exit(1)
	}
	defer func() {
		_ = healer.Close()
	}()

	if err := selfheal.TouchHealthFile(cfg.HealthFile); err != nil {
		log.Printf("failed to initialize heartbeat file: %v", err)
	}

	if cfg.StartPeriod > 0 {
		log.Printf("Monitoring containers for unhealthy status in %s", cfg.StartPeriod)
		timer := time.NewTimer(cfg.StartPeriod)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}

	healer.CheckAndHeal(ctx)

	ticker := time.NewTicker(cfg.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			healer.CheckAndHeal(ctx)
		}
	}
}

func setupLogging(logFilePath string) (*os.File, error) {
	if logFilePath == "" {
		log.SetOutput(os.Stdout)
		return nil, nil
	}

	f, err := os.OpenFile(logFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return nil, err
	}

	log.SetOutput(io.MultiWriter(os.Stdout, f))
	return f, nil
}

func validateUnixSocket(sockPath string) error {
	info, err := os.Stat(sockPath)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("path %s exists but is not a unix socket", sockPath)
	}
	return nil
}

func runPassthroughCommand(args []string) int {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode()
		}
		fmt.Fprintf(os.Stderr, "failed running command %s: %v\n", args[0], err)
		return 1
	}
	return 0
}
