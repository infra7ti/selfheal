// @file internal/selfheal/healthcheck.go
// @brief Heartbeat writer and self-healthcheck probe for distroless containers
// SPDX-FileCopyrightText: 2026 Christian Tosta
// SPDX-License-Identifier: GPL-3.0-only

package selfheal

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/moby/moby/client"
)

const DefaultHealthFile = "/tmp/selfheal.health"

// TouchHealthFile atomically updates the heartbeat file with the current Unix timestamp.
func TouchHealthFile(path string) error {
	if path == "" {
		return nil
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".selfheal-health-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		_ = os.Remove(tmpName)
	}()

	if _, err := tmp.WriteString(strconv.FormatInt(time.Now().Unix(), 10) + "\n"); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// RunHealthCheck verifies both the recent heartbeat timestamp and Docker/Moby API connectivity.
func RunHealthCheck(ctx context.Context, cfg Config) error {
	if err := verifyHeartbeat(cfg.HealthFile, cfg.MaxHeartbeatAge()); err != nil {
		return err
	}

	h, err := NewHealer(cfg, nil)
	if err != nil {
		return fmt.Errorf(tr("healthcheck client init failed: %w"), err)
	}
	defer func() { _ = h.Close() }()

	pingCtx, cancel := context.WithTimeout(ctx, cfg.RequestTimeout)
	defer cancel()

	if _, err := h.cli.Ping(pingCtx, client.PingOptions{}); err != nil {
		return fmt.Errorf(tr("healthcheck daemon ping failed: %w"), err)
	}
	return nil
}

func verifyHeartbeat(path string, maxAge time.Duration) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf(tr("failed to read heartbeat file %s: %w"), path, err)
	}
	ts, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil {
		return fmt.Errorf(tr("invalid heartbeat timestamp in %s: %w"), path, err)
	}

	age := time.Since(time.Unix(ts, 0))
	if age > maxAge {
		return fmt.Errorf(tr("heartbeat is stale (%s > %s)"), age.Round(time.Second), maxAge)
	}
	return nil
}
