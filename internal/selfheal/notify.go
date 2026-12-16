// @file internal/selfheal/notify.go
// @brief Limited and asynchronous notifications (Webhook, Apprise) and post-restart hook
// SPDX-FileCopyrightText: 2026 Christian Tosta
// SPDX-License-Identifier: GPL-3.0-only

package selfheal

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"
)

const (
	maxConcurrentNotifications = 8
	maxResponseBodyBytes       = 1 << 20 // 1 MiB
)

type Notifier struct {
	cfg        Config
	httpClient *http.Client
	sem        chan struct{}
	wg         sync.WaitGroup
}

func NewNotifier(cfg Config) *Notifier {
	return &Notifier{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: cfg.RequestTimeout,
			Transport: &http.Transport{
				MaxIdleConns:        16,
				IdleConnTimeout:     30 * time.Second,
				TLSHandshakeTimeout: 10 * time.Second,
			},
		},
		sem: make(chan struct{}, maxConcurrentNotifications),
	}
}

func (n *Notifier) Close() {
	n.wg.Wait()
	if n.httpClient != nil {
		n.httpClient.CloseIdleConnections()
	}
}

func (n *Notifier) NotifyRestart(ctx context.Context, name, shortID, state string, timeout int, succeeded bool) {
	if ctx.Err() != nil {
		return
	}

	var msg string
	if succeeded {
		msg = fmt.Sprintf(tr("Container %s (%s) found to be unhealthy. Successfully restarted the container!"), name, shortID)
	} else {
		msg = fmt.Sprintf(tr("Container %s (%s) found to be unhealthy. Failed to restart the container!"), name, shortID)
	}

	if n.cfg.WebhookURL != "" {
		n.spawn(ctx, func(runCtx context.Context) {
			payload := map[string]string{n.cfg.WebhookJSONEntry: msg}
			n.postJSON(runCtx, n.cfg.WebhookURL, payload, "webhook")
		})
	}

	if n.cfg.AppriseURL != "" {
		n.spawn(ctx, func(runCtx context.Context) {
			payload := map[string]string{"title": "Selfheal", "body": msg}
			n.postJSON(runCtx, n.cfg.AppriseURL, payload, "apprise")
		})
	}

	if n.cfg.PostRestartScript != "" {
		n.spawn(ctx, func(runCtx context.Context) {
			n.runPostRestartScript(runCtx, name, shortID, state, timeout)
		})
	}
}

func (n *Notifier) spawn(parentCtx context.Context, fn func(context.Context)) {
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()

		select {
		case n.sem <- struct{}{}:
			defer func() { <-n.sem }()
		case <-parentCtx.Done():
			return
		}

		reqCtx, cancel := context.WithTimeout(parentCtx, n.cfg.RequestTimeout)
		defer cancel()
		fn(reqCtx)
	}()
}

func (n *Notifier) postJSON(ctx context.Context, targetURL string, data any, kind string) {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(data); err != nil {
		log.Printf("failed to encode %s payload: %v", kind, err)
		return
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, &buf)
	if err != nil {
		log.Printf("failed to create %s request: %v", kind, err)
		return
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.httpClient.Do(req)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("failed to send %s notification: %v", kind, err)
		}
		return
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBodyBytes))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		log.Printf("%s notification returned HTTP status %d", kind, resp.StatusCode)
	}
}

func (n *Notifier) runPostRestartScript(ctx context.Context, name, shortID, state string, timeout int) {
	resolvedPath, err := validateExecutable(n.cfg.PostRestartScript)
	if err != nil {
		log.Printf("invalid POST_RESTART_SCRIPT (%s): %v", n.cfg.PostRestartScript, err)
		return
	}

	cmd := exec.CommandContext(ctx, resolvedPath, name, shortID, state, strconv.Itoa(timeout))
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("failed to execute POST_RESTART_SCRIPT: %v (output: %s)", err, stringsTrimSpaceLimit(string(out), 1024))
		}
	}
}

func validateExecutable(scriptPath string) (string, error) {
	resolved, err := exec.LookPath(scriptPath)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("%s", tr("path points to a directory"))
	}
	if info.Mode()&0111 == 0 {
		return "", fmt.Errorf("%s", tr("file does not have execute permission"))
	}
	return resolved, nil
}

func stringsTrimSpaceLimit(s string, maxLen int) string {
	if len(s) > maxLen {
		s = s[:maxLen] + "...(truncated)"
	}
	return s
}
