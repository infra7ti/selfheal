// @file internal/selfheal/config.go
// @brief Loads flags via environment variables with SELFHEAL and AUTOHEAL compatibility
// SPDX-FileCopyrightText: 2026 Christian Tosta
// SPDX-License-Identifier: GPL-3.0-only

package selfheal

import (
	"crypto/tls"
	"crypto/x509"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DockerSock         string
	CertsDir           string
	CACertPath         string
	ClientCertPath     string
	ClientKeyPath      string
	InsecureSkipVerify bool
	HealthCheck        bool
	HealthFile         string
	LogFile            string
	Locale             string
	RequestTimeout     time.Duration
	WebhookURL         string
	WebhookJSONEntry   string
	AppriseURL         string
	PostRestartScript  string
	ContainerLabel     string
	StartPeriod        time.Duration
	Interval           time.Duration
	DefaultStopTimeout int
	OnlyMonitorRunning bool
	Args               []string
}

func LoadConfig(args []string, stderr io.Writer) (Config, error) {
	defaults := Config{
		DockerSock:         envStringFallback([]string{"SELFHEAL_DOCKER_SOCK", "DOCKER_SOCK", "DOCKER_HOST"}, "/var/run/docker.sock"),
		CertsDir:           envStringFallback([]string{"SELFHEAL_CERTS_DIR", "AUTOHEAL_CERTS_DIR"}, "/certs"),
		CACertPath:         envStringFallback([]string{"SELFHEAL_CA_CERT", "DOCKER_CA_CERT"}, ""),
		ClientCertPath:     envStringFallback([]string{"SELFHEAL_CLIENT_CERT", "DOCKER_CLIENT_CERT"}, ""),
		ClientKeyPath:      envStringFallback([]string{"SELFHEAL_CLIENT_KEY", "DOCKER_CLIENT_KEY"}, ""),
		InsecureSkipVerify: envBoolFallback([]string{"SELFHEAL_INSECURE_TLS", "AUTOHEAL_INSECURE_TLS"}, false),
		HealthFile:         envStringFallback([]string{"SELFHEAL_HEALTH_FILE"}, DefaultHealthFile),
		LogFile:            envStringFallback([]string{"SELFHEAL_LOG_FILE", "AUTOHEAL_LOG_FILE"}, ""),
		Locale:             DetectLocale(),
		RequestTimeout:     time.Duration(envIntFallback([]string{"SELFHEAL_REQUEST_TIMEOUT", "CURL_TIMEOUT"}, 30)) * time.Second,
		WebhookURL:         envStringFallback([]string{"SELFHEAL_WEBHOOK_URL", "WEBHOOK_URL"}, ""),
		WebhookJSONEntry:   envStringFallback([]string{"SELFHEAL_WEBHOOK_JSON_ENTRY", "WEBHOOK_JSON_ENTRY"}, "text"),
		AppriseURL:         envStringFallback([]string{"SELFHEAL_APPRISE_URL", "APPRISE_URL"}, ""),
		PostRestartScript:  envStringFallback([]string{"SELFHEAL_POST_RESTART_SCRIPT", "POST_RESTART_SCRIPT"}, ""),
		ContainerLabel:     envStringFallback([]string{"SELFHEAL_CONTAINER_LABEL", "AUTOHEAL_CONTAINER_LABEL"}, "autoheal"),
		StartPeriod:        time.Duration(envIntFallback([]string{"SELFHEAL_START_PERIOD", "AUTOHEAL_START_PERIOD"}, 0)) * time.Second,
		Interval:           time.Duration(envIntFallback([]string{"SELFHEAL_INTERVAL", "AUTOHEAL_INTERVAL"}, 5)) * time.Second,
		DefaultStopTimeout: envIntFallback([]string{"SELFHEAL_DEFAULT_STOP_TIMEOUT", "AUTOHEAL_DEFAULT_STOP_TIMEOUT"}, 10),
		OnlyMonitorRunning: envBoolFallback([]string{"SELFHEAL_ONLY_MONITOR_RUNNING", "AUTOHEAL_ONLY_MONITOR_RUNNING"}, false),
	}

	fs := flag.NewFlagSet("selfheal", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintf(stderr, tr("Usage of %s:\n"), fs.Name())
		fs.PrintDefaults()
	}

	fs.StringVar(&defaults.DockerSock, "docker-sock", defaults.DockerSock, tr("Docker socket path or tcp:// / tcps:// daemon endpoint"))
	fs.StringVar(&defaults.CertsDir, "certs-dir", defaults.CertsDir, tr("Default TLS certificates directory (ca.pem, client-cert.pem, client-key.pem)"))
	fs.StringVar(&defaults.CACertPath, "ca-cert", defaults.CACertPath, tr("Explicit path to CA certificate (PEM)"))
	fs.StringVar(&defaults.ClientCertPath, "client-cert", defaults.ClientCertPath, tr("Explicit path to client certificate (PEM)"))
	fs.StringVar(&defaults.ClientKeyPath, "client-key", defaults.ClientKeyPath, tr("Explicit path to client private key (PEM)"))
	fs.BoolVar(&defaults.InsecureSkipVerify, "insecure-tls", defaults.InsecureSkipVerify, tr("Skip TLS server certificate verification (not recommended)"))
	fs.BoolVar(&defaults.HealthCheck, "healthcheck", false, tr("Run self-healthcheck probe and exit"))
	fs.StringVar(&defaults.HealthFile, "health-file", defaults.HealthFile, tr("Path to heartbeat file used by --healthcheck"))
	fs.StringVar(&defaults.LogFile, "log-file", defaults.LogFile, tr("Path to log file (empty uses standard output only)"))
	fs.StringVar(&defaults.Locale, "locale", defaults.Locale, tr("Locale for PO translations (e.g., en, pt_BR)"))
	fs.DurationVar(&defaults.RequestTimeout, "timeout", defaults.RequestTimeout, tr("HTTP/Docker request timeout (e.g., 30s)"))
	fs.StringVar(&defaults.WebhookURL, "webhook-url", defaults.WebhookURL, tr("Webhook URL for notifications"))
	fs.StringVar(&defaults.WebhookJSONEntry, "webhook-entry", defaults.WebhookJSONEntry, tr("JSON key used in webhook payload"))
	fs.StringVar(&defaults.AppriseURL, "apprise-url", defaults.AppriseURL, tr("Apprise endpoint URL"))
	fs.StringVar(&defaults.PostRestartScript, "post-restart-script", defaults.PostRestartScript, tr("Path to script or executable run after restart"))
	fs.StringVar(&defaults.ContainerLabel, "label", defaults.ContainerLabel, tr("Target label to monitor or 'all'"))
	fs.DurationVar(&defaults.StartPeriod, "start-period", defaults.StartPeriod, tr("Initial delay before monitoring starts (e.g., 10s)"))
	fs.DurationVar(&defaults.Interval, "interval", defaults.Interval, tr("Polling interval between checks (e.g., 5s)"))
	fs.IntVar(&defaults.DefaultStopTimeout, "stop-timeout", defaults.DefaultStopTimeout, tr("Default stop timeout in seconds"))
	fs.BoolVar(&defaults.OnlyMonitorRunning, "only-running", defaults.OnlyMonitorRunning, tr("Monitor only containers in running state"))

	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

	if defaults.Interval <= 0 {
		return Config{}, fmt.Errorf(tr("invalid interval (%s): must be greater than zero"), defaults.Interval)
	}
	if defaults.RequestTimeout <= 0 {
		return Config{}, fmt.Errorf(tr("invalid timeout (%s): must be greater than zero"), defaults.RequestTimeout)
	}
	if defaults.DefaultStopTimeout < 0 {
		return Config{}, fmt.Errorf(tr("invalid stop-timeout (%d): cannot be negative"), defaults.DefaultStopTimeout)
	}
	if defaults.WebhookURL != "" && !hasValidHTTPScheme(defaults.WebhookURL) {
		return Config{}, fmt.Errorf(tr("invalid webhook-url: must use http:// or https://"))
	}
	if defaults.AppriseURL != "" && !hasValidHTTPScheme(defaults.AppriseURL) {
		return Config{}, fmt.Errorf(tr("invalid apprise-url: must use http:// or https://"))
	}

	defaults.Args = fs.Args()
	return defaults, nil
}

func (c Config) IsTCPS() bool {
	return strings.HasPrefix(c.DockerSock, "tcps://")
}

func (c Config) IsTCP() bool {
	return strings.HasPrefix(c.DockerSock, "tcp://")
}

func (c Config) UnixSocketPath() string {
	if c.IsTCPS() || c.IsTCP() {
		return ""
	}
	return strings.TrimPrefix(c.DockerSock, "unix://")
}

func (c Config) TLSConfig() (*tls.Config, error) {
	if !c.IsTCPS() {
		return nil, nil
	}

	caPath := c.CACertPath
	if caPath == "" {
		caPath = filepath.Join(c.CertsDir, "ca.pem")
	}
	certPath := c.ClientCertPath
	if certPath == "" {
		certPath = filepath.Join(c.CertsDir, "client-cert.pem")
	}
	keyPath := c.ClientKeyPath
	if keyPath == "" {
		keyPath = filepath.Join(c.CertsDir, "client-key.pem")
	}

	tlsCfg := &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: c.InsecureSkipVerify,
	}

	if !c.InsecureSkipVerify {
		caPEM, err := os.ReadFile(caPath)
		if err != nil {
			return nil, fmt.Errorf(tr("failed to read CA %s: %w"), caPath, err)
		}
		certPool := x509.NewCertPool()
		if !certPool.AppendCertsFromPEM(caPEM) {
			return nil, fmt.Errorf(tr("failed to append CA certificate from %s"), caPath)
		}
		tlsCfg.RootCAs = certPool
	}

	if fileExists(certPath) || fileExists(keyPath) || c.ClientCertPath != "" || c.ClientKeyPath != "" {
		clientCert, err := tls.LoadX509KeyPair(certPath, keyPath)
		if err != nil {
			return nil, fmt.Errorf(tr("failed to load client certificate/key pair (%s, %s): %w"), certPath, keyPath, err)
		}
		tlsCfg.Certificates = []tls.Certificate{clientCert}
	}

	return tlsCfg, nil
}

func (c Config) MaxHeartbeatAge() time.Duration {
	return (c.Interval * 2) + c.RequestTimeout + (5 * time.Second)
}

func hasValidHTTPScheme(rawURL string) bool {
	lower := strings.ToLower(strings.TrimSpace(rawURL))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

func fileExists(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func envStringFallback(keys []string, fallback string) string {
	for _, key := range keys {
		if val, ok := os.LookupEnv(key); ok && val != "" {
			return val
		}
	}
	return fallback
}

func envIntFallback(keys []string, fallback int) int {
	for _, key := range keys {
		val, ok := os.LookupEnv(key)
		if !ok || val == "" {
			continue
		}
		parsed, err := strconv.Atoi(val)
		if err == nil {
			return parsed
		}
	}
	return fallback
}

func envBoolFallback(keys []string, fallback bool) bool {
	for _, key := range keys {
		val, ok := os.LookupEnv(key)
		if !ok || val == "" {
			continue
		}
		parsed, err := strconv.ParseBool(val)
		if err == nil {
			return parsed
		}
	}
	return fallback
}
