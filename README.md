# selfheal

A lightweight, dependency-free Go reimplementation of [`autoheal`](https://github.com/willfarrell/docker-autoheal) that monitors Docker/Moby containers with an `unhealthy` health status, restarts eligible containers automatically, and dispatches optional notifications or post-restart hooks.

Built on **Wolfi** using **Melange** and **Apko**, the multi-architecture distroless OCI image (`linux/amd64` and `linux/arm64`) weighs **~3.3 MB** and includes a built-in `--healthcheck` probe, embedded `.po` internationalization (`i18n`), TLS 1.2+ support, and optional file logging.

---

## Features

- **Automatic Unhealthy Container Recovery:** Connects to the Docker/Moby API and restarts containers reporting `unhealthy` health checks.
- **Label-Based Control:** Monitors containers with `autoheal=true` by default (or all containers when `SELFHEAL_CONTAINER_LABEL=all`), supports case-insensitive opt-out (`autoheal=false` / `selfheal=false`), and per-container stop timeouts (`autoheal.stop.timeout` / `selfheal.stop.timeout`).
- **Safe Restart Guardrails:** Skips containers already in a `restarting` state or marked for removal, and optionally restricts monitoring strictly to `running` containers (`SELFHEAL_ONLY_MONITOR_RUNNING=true`).
- **Distroless Self-Healthcheck:** Includes a native `--healthcheck` probe that verifies both the polling loop heartbeat and Docker/Moby daemon connectivity without requiring a shell or external tools.
- **Flexible Connectivity & TLS:** Supports local Unix sockets (`/var/run/docker.sock`), `tcp://`, and `tcps://` endpoints with TLS 1.2+, custom CA bundles, and mutual TLS (mTLS) client certificates.
- **Notifications & Hooks:** Dispatches bounded asynchronous alerts via generic JSON webhooks (`SELFHEAL_WEBHOOK_URL`), [Apprise API](https://github.com/caronc/apprise) (`SELFHEAL_APPRISE_URL`), or custom post-restart executable scripts (`SELFHEAL_POST_RESTART_SCRIPT`).
- **Embedded Localization (`i18n`):** Embeds `.po` catalogs directly into the static binary via `go:embed` (`en`, `pt_BR`), configurable via `--locale` or `SELFHEAL_LOCALE` / `LC_ALL` / `LANG`.

---

## Quick Start with Docker Compose

### 1. Deploy `selfheal`

Create a `compose.yml` file to run `selfheal` with access to the Docker daemon socket:

```yaml
services:
  selfheal:
    image: infra7/selfheal:latest
    container_name: selfheal
    restart: unless-stopped
    user: "0:0" # Required to access /var/run/docker.sock (or match host docker group GID)
    environment:
      TZ: America/Sao_Paulo
      SELFHEAL_INTERVAL: 10
      SELFHEAL_START_PERIOD: 30
      SELFHEAL_DEFAULT_STOP_TIMEOUT: 10
      SELFHEAL_CONTAINER_LABEL: autoheal
      SELFHEAL_ONLY_MONITOR_RUNNING: "true"
      # Optional notifications:
      # SELFHEAL_WEBHOOK_URL: https://example.com
      # SELFHEAL_APPRISE_URL: http://apprise:8000/notify/apprise
    healthcheck:
      test: ["CMD", "/usr/bin/selfheal", "--healthcheck"]
      interval: 15s
      timeout: 5s
      retries: 3
      start_period: 10s
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
```

Start the service:

```bash
docker compose up -d
```

### 2. Configure Monitored Containers (Labels)

For `selfheal` to monitor and restart a service, the target container **must define a `healthcheck`** and include the **`autoheal=true`** label:

```yaml
services:
  webapp:
    image: nginx:alpine
    restart: unless-stopped
    labels:
      - "autoheal=true"
      - "autoheal.stop.timeout=20" # Optional: override stop timeout (in seconds) for this container
    healthcheck:
      test: ["CMD", "wget", "-q", "--spider", "http://localhost/health"]
      interval: 15s
      timeout: 5s
      retries: 3
      start_period: 10s
```

#### Available Container Labels

| Label | Values | Description |
| :--- | :--- | :--- |
| `autoheal` / `selfheal` | `true` / `false` | Enables or explicitly excludes the container from being restarted by `selfheal` (`false` is case-insensitive). |
| `autoheal.stop.timeout` / `selfheal.stop.timeout` | Integer (seconds) | Overrides `SELFHEAL_DEFAULT_STOP_TIMEOUT` when stopping this specific container. |

> **Tip:** If you set `SELFHEAL_CONTAINER_LABEL=all` on the `selfheal` service, it will monitor **every** container with a configured `healthcheck`, except those explicitly labeled with `autoheal=false` or `selfheal=false`.

---

## Configuration Reference

All options can be configured via `SELFHEAL_*` environment variables (with fallback to legacy `AUTOHEAL_*` / standard variables) or overridden via CLI flags. For the full manual page, run:

```shell
man <(curl -fsSL https://raw.githubusercontent.com/infra7ti/selfheal/refs/heads/main/man/selfheal.1)
```

### General & Monitoring

| Environment Variable(s) | CLI Flag | Default | Description |
| :--- | :--- | :--- | :--- |
| `SELFHEAL_CONTAINER_LABEL`, `AUTOHEAL_CONTAINER_LABEL` | `--label` | `autoheal` | Label key required on monitored containers (`all` monitors all containers unless `autoheal=false` or `selfheal=false`). |
| `SELFHEAL_INTERVAL`, `AUTOHEAL_INTERVAL` | `--interval` | `5` (`5s`) | Polling interval between health check scans (integer seconds in env; duration string in flag). |
| `SELFHEAL_START_PERIOD`, `AUTOHEAL_START_PERIOD` | `--start-period` | `0` (`0s`) | Initial grace period before `selfheal` begins monitoring containers (integer seconds in env; duration string in flag). |
| `SELFHEAL_DEFAULT_STOP_TIMEOUT`, `AUTOHEAL_DEFAULT_STOP_TIMEOUT` | `--stop-timeout` | `10` | Default timeout (in seconds) to wait for graceful container shutdown before killing. |
| `SELFHEAL_ONLY_MONITOR_RUNNING`, `AUTOHEAL_ONLY_MONITOR_RUNNING` | `--only-running` | `false` | When `true`, ignores containers that are not currently in the `running` state. |
| `SELFHEAL_REQUEST_TIMEOUT`, `CURL_TIMEOUT` | `--timeout` | `30` (`30s`) | Request timeout for Docker and HTTP notification calls (integer seconds in env; duration string in flag). |
| `SELFHEAL_LOG_FILE`, `AUTOHEAL_LOG_FILE` | `--log-file` | *(empty)* | Optional file path to append logs (`0600` permissions) in addition to `stdout`. |
| `SELFHEAL_LOCALE`, `LC_ALL`, `LANG` | `--locale` | *(auto)* | Active translation catalog (e.g., `en`, `pt_BR`). Falls back to `en`. |
| `SELFHEAL_HEALTH_FILE` | `--health-file` | `/tmp/selfheal.health` | Heartbeat file path written on each cycle and checked by `--healthcheck`. |
| *(via flag)* | `--healthcheck` | `false` | Run the self-healthcheck probe and exit (`0` if healthy, `1` if unhealthy). |
| *(via flag)* | `--version` | — | Print the `selfheal` version and exit. |

### Docker / Moby Connection & TLS

| Environment Variable(s) | CLI Flag | Default | Description |
| :--- | :--- | :--- | :--- |
| `SELFHEAL_DOCKER_SOCK`, `DOCKER_SOCK`, `DOCKER_HOST` | `--docker-sock` | `/var/run/docker.sock` | Docker/Moby daemon endpoint (`unix://`, `tcp://`, or `tcps://`). |
| `SELFHEAL_CERTS_DIR`, `AUTOHEAL_CERTS_DIR` | `--certs-dir` | `/certs` | Default directory containing `ca.pem`, `client-cert.pem`, and `client-key.pem`. |
| `SELFHEAL_CA_CERT`, `DOCKER_CA_CERT` | `--ca-cert` | *(empty)* | Explicit path to the CA certificate bundle (`ca.pem`). |
| `SELFHEAL_CLIENT_CERT`, `DOCKER_CLIENT_CERT` | `--client-cert` | *(empty)* | Explicit path to the client TLS certificate (`client-cert.pem`). |
| `SELFHEAL_CLIENT_KEY`, `DOCKER_CLIENT_KEY` | `--client-key` | *(empty)* | Explicit path to the client TLS private key (`client-key.pem`). |
| `SELFHEAL_INSECURE_TLS`, `AUTOHEAL_INSECURE_TLS` | `--insecure-tls` | `false` | Skip TLS server certificate verification (not recommended for production). |

### Notifications & Post-Restart Hooks

| Environment Variable(s) | CLI Flag | Default | Description |
| :--- | :--- | :--- | :--- |
| `SELFHEAL_WEBHOOK_URL`, `WEBHOOK_URL` | `--webhook-url` | *(empty)* | HTTP/HTTPS endpoint to receive a JSON payload upon container restart. |
| `SELFHEAL_WEBHOOK_JSON_ENTRY`, `WEBHOOK_JSON_ENTRY` | `--webhook-entry` | `text` | JSON key used for the notification message body in webhook payloads. |
| `SELFHEAL_APPRISE_URL`, `APPRISE_URL` | `--apprise-url` | *(empty)* | HTTP/HTTPS Apprise API endpoint URL (e.g., `http://apprise:8000/notify/apprise`). |
| `SELFHEAL_POST_RESTART_SCRIPT`, `POST_RESTART_SCRIPT` | `--post-restart-script` | *(empty)* | Path to an executable script invoked after a container restart attempt. |

---

## Building from Source

This project includes a modular `Makefile` supporting local Go builds, Wolfi `.apk` packaging via **Melange**, and multi-arch OCI image builds via **Apko**.

```bash
# Build local binary (use STATIC=true for CGO_ENABLED=0)
make build

# Build multi-arch Wolfi .apk packages (x86_64, aarch64)
make package ARCHS=x86_64,aarch64

# Build local multi-arch OCI tarball (set LOAD_IMAGE=true to load into Docker/Podman)
make image VENDOR=local LOAD_IMAGE=true

# Run local container integration tests via Compose
make test

# Publish multi-arch OCI image to registry
make publish VENDOR=local TAGS="latest 0.2 0.2.0"
```

---

## License

This project is licensed under the **GNU General Public License v3.0** (`GPL-3.0-only`). See the [LICENSE](LICENSE.md) file for details.
