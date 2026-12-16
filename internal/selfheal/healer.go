// @file internal/selfheal/healer.go
// @brief Monitor for unhealthy containers and restart them via Moby/Docker API
// SPDX-FileCopyrightText: 2026 Christian Tosta
// SPDX-License-Identifier: GPL-3.0-only

package selfheal

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/moby/moby/client"
)

type Healer struct {
	cli      *client.Client
	cfg      Config
	notifier *Notifier
}

func NewHealer(cfg Config, notifier *Notifier) (*Healer, error) {
	opts := []client.Opt{
		client.FromEnv,
		client.WithAPIVersionNegotiation(),
	}

	switch {
	case cfg.IsTCPS():
		host := "https://" + strings.TrimPrefix(cfg.DockerSock, "tcps://")
		opts = append(opts, client.WithHost(host))
	case cfg.IsTCP():
		opts = append(opts, client.WithHost(cfg.DockerSock))
	default:
		sockPath := cfg.UnixSocketPath()
		if sockPath == "" {
			return nil, fmt.Errorf("%s", tr("empty unix socket path"))
		}
		opts = append(opts, client.WithHost("unix://"+sockPath))
	}

	if cfg.IsTCPS() {
		tlsCfg, err := cfg.TLSConfig()
		if err != nil {
			return nil, err
		}
		transport := &http.Transport{
			TLSClientConfig:     tlsCfg,
			MaxIdleConns:        10,
			IdleConnTimeout:     30 * time.Second,
			TLSHandshakeTimeout: 10 * time.Second,
		}
		httpClient := &http.Client{
			Timeout:   cfg.RequestTimeout,
			Transport: transport,
		}
		opts = append(opts, client.WithHTTPClient(httpClient))
	}

	cli, err := client.New(opts...)
	if err != nil {
		return nil, fmt.Errorf(tr("failed to create moby client: %v"), err)
	}

	return &Healer{
		cli:      cli,
		cfg:      cfg,
		notifier: notifier,
	}, nil
}

func (h *Healer) Close() error {
	if h.cli == nil {
		return nil
	}
	return h.cli.Close()
}

func (h *Healer) CheckAndHeal(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}

	f := make(client.Filters)
	f.Add("health", "unhealthy")

	if h.cfg.ContainerLabel != "all" {
		f.Add("label", fmt.Sprintf("%s=true", h.cfg.ContainerLabel))
	}
	if h.cfg.OnlyMonitorRunning {
		f.Add("status", "running")
	}

	listCtx, cancelList := context.WithTimeout(ctx, h.cfg.RequestTimeout)
	res, err := h.cli.ContainerList(listCtx, client.ContainerListOptions{
		Filters: f,
	})
	cancelList()
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		log.Printf("failed to list unhealthy containers: %v", err)
		return
	}

	if err := TouchHealthFile(h.cfg.HealthFile); err != nil {
		log.Printf("failed to update heartbeat file: %v", err)
	}

	now := time.Now().Format("02-01-2006 15:04:05")
	for _, c := range res.Items {
		if ctx.Err() != nil {
			return
		}
		if isDisabledByLabel(c.Labels) {
			continue
		}

		shortID := c.ID
		if len(shortID) > 12 {
			shortID = shortID[:12]
		}

		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		if name == "" {
			log.Printf("%s Container name of (%s) is empty/null - don't restart", now, shortID)
			continue
		}
		if string(c.State) == "restarting" {
			log.Printf("%s Container %s (%s) found to be restarting - don't restart", now, name, shortID)
			continue
		}

		stopTimeout := resolveStopTimeout(c.Labels, h.cfg.DefaultStopTimeout)

		log.Printf("%s Container %s (%s) found to be unhealthy - Restarting container now with %ds timeout", now, name, shortID, stopTimeout)

		restartCtx, cancelRestart := context.WithTimeout(ctx, h.cfg.RequestTimeout)
		_, err := h.cli.ContainerRestart(restartCtx, c.ID, client.ContainerRestartOptions{
			Timeout: &stopTimeout,
		})
		cancelRestart()

		if err != nil {
			if ctx.Err() != nil {
				return
			}
			errMsg := strings.ToLower(err.Error())
			if strings.Contains(errMsg, "is marked for removal") || strings.Contains(errMsg, "no such container") {
				log.Printf("%s Container %s (%s) is being removed or no longer exists - skipping", now, name, shortID)
				continue
			}
			log.Printf("%s Restarting container %s (%s) failed: %v", now, name, shortID, err)
			if h.notifier != nil {
				h.notifier.NotifyRestart(ctx, name, shortID, string(c.State), stopTimeout, false)
			}
			continue
		}

		if h.notifier != nil {
			h.notifier.NotifyRestart(ctx, name, shortID, string(c.State), stopTimeout, true)
		}
	}
}

func isDisabledByLabel(labels map[string]string) bool {
	if labels == nil {
		return false
	}
	return strings.EqualFold(labels["autoheal"], "false") || strings.EqualFold(labels["selfheal"], "false")
}

func resolveStopTimeout(labels map[string]string, fallback int) int {
	if labels == nil {
		return fallback
	}
	for _, key := range []string{"selfheal.stop.timeout", "autoheal.stop.timeout"} {
		if rawTimeout, ok := labels[key]; ok && rawTimeout != "" {
			if parsed, err := strconv.Atoi(rawTimeout); err == nil && parsed >= 0 {
				return parsed
			}
		}
	}
	return fallback
}
