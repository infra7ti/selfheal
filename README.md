# selfheal

A lightweight, dependency-free Go reimplementation of [`autoheal`](https://github.com/willfarrell/docker-autoheal) that monitors Docker/Moby containers with an `unhealthy` health status, restarts eligible containers automatically, and dispatches optional notifications or post-restart hooks.

Built on **Wolfi** using **Melange** and **Apko**, the multi-architecture OCI image (`linux/amd64` and `linux/arm64`) weighs **~3.3 MB** and includes embedded `.po` internationalization (`i18n`), TLS 1.2+ support, and optional file logging.

---

## Features

- **Automatic Unhealthy Container Recovery:** Connects to the Docker/Moby API and restarts containers reporting `unhealthy` health checks.
- **Label-Based Control:** Monitors containers with `autoheal=true` by default (or all containers when `CONTAINER_LABEL=all`), supports per-container opt-out (`autoheal=false`), and custom stop timeouts (`autoheal.stop.timeout`).
- **Safe Restart Guardrails:** Skips containers already in a `restarting` state or marked for removal, and optionally restricts monitoring strictly to `running` containers (`ONLY_MONITOR_RUNNING=true`).
- **Flexible Connectivity & TLS:** Supports local Unix sockets (`/var/run/docker.sock`), `tcp://`, and `tcps://` endpoints with TLS 1.2+, custom CA bundles, and mutual TLS (mTLS) client certificates.
- **Notifications & Hooks:** Dispatches bounded asynchronous alerts via generic JSON webhooks (`WEBHOOK_URL`), [Apprise](https://github.com/caronc/apprise) (`APPRISE_URL`), or custom post-restart executable scripts (`POST_RESTART_SCRIPT`).
- **Embedded Localization (`i18n`):** Embeds `.po` catalogs directly into the static binary via `go:embed` (`en`, `pt_BR`), configurable via `--locale` or standard `LC_ALL`/`LANG` variables.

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
      INTERVAL: 10s
      START_PERIOD: 30s
      DEFAULT_STOP_TIMEOUT: 10
      CONTAINER_LABEL: autoheal
      ONLY_MONITOR_RUNNING: "true"
      # Optional notifications:
      # WEBHOOK_URL: https://example.com
      # APPRISE_URL: http://apprise:8000/notify/apprise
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
| `autoheal` | `true` / `false` | Enables or explicitly excludes the container from being restarted by `selfheal`. |
| `autoheal.stop.timeout` | Integer (seconds) | Overrides `DEFAULT_STOP_TIMEOUT` when stopping this specific container. |

> **Tip:** If you set `CONTAINER_LABEL=all` on the `selfheal` service, it will monitor **every** container with a configured `healthcheck`, except those explicitly labeled with `autoheal=false`.

---

## Configuration Reference

All options can be configured via environment variables or overridden via CLI flags. For more information, run:

```shell
man <(curl -fsSL https://raw.githubusercontent.com/infra7ti/selfheal/refs/heads/main/man/selfheal.1)
```

### General & Monitoring

| Environment Variable | CLI Flag | Default | Description |
| :--- | :--- | :--- | :--- |
| `CONTAINER_LABEL` | `--container-label` | `autoheal` | Label key required on monitored containers (`all` monitors all containers unless `autoheal=false`). |
| `INTERVAL` | `--interval` | `5s` | Polling interval between health check scans (e.g., `5s`, `1m`). |
| `START_PERIOD` | `--start-period` | `0s` | Initial grace period before `selfheal` begins monitoring containers after startup. |
| `DEFAULT_STOP_TIMEOUT` | `--default-stop-timeout` | `10` | Default timeout (in seconds) to wait for graceful container shutdown before killing. |
| `ONLY_MONITOR_RUNNING` | `--only-monitor-running` | `false` | When `true`, ignores containers that are not currently in the `running` state. |
| `SELFHEAL_LOG_FILE` | `--log-file` | *(empty)* | Optional file path to append logs (`0600` permissions) in addition to `stdout`. |
| `SELFHEAL_LOCALE` | `--locale` | *(auto)* | Active translation catalog (e.g., `en`, `pt_BR`). Falls back to `LC_ALL` / `LANG`. |

### Docker / Moby Connection & TLS

| Environment Variable | CLI Flag | Default | Description |
| :--- | :--- | :--- | :--- |
| `DOCKER_HOST` | `--docker-host` | `unix:///var/run/docker.sock` | Docker/Moby daemon endpoint (`unix://`, `tcp://`, or `tcps://`). |
| `DOCKER_TLS_VERIFY` | `--tls-verify` | `false` | Enable TLS verification when connecting over TCP. |
| `DOCKER_CERT_PATH` | `--cert-path` | *(empty)* | Directory containing `ca.pem`, `cert.pem`, and `key.pem`. |
| *(via flag)* | `--ca-cert` | *(empty)* | Explicit path to the CA certificate bundle (`ca.pem`). |
| *(via flag)* | `--client-cert` | *(empty)* | Explicit path to the client TLS certificate (`client-cert.pem`). |
| *(via flag)* | `--client-key` | *(empty)* | Explicit path to the client TLS private key (`client-key.pem`). |
| *(via flag)* | `--insecure-tls` | `false` | Skip TLS certificate verification (not recommended for production). |

### Notifications & Post-Restart Hooks

| Environment Variable | CLI Flag | Default | Description |
| :--- | :--- | :--- | :--- |
| `WEBHOOK_URL` | `--webhook-url` | *(empty)* | HTTP/HTTPS endpoint to receive a JSON payload upon container restart. |
| `WEBHOOK_JSON_ENTRY` | `--webhook-json-entry` | `text` | JSON key used for the notification message body in webhook payloads. |
| `APPRISE_URL` | `--apprise-url` | *(empty)* | Apprise notification URL (e.g., http://apprise:8000/notify/apprise). |
| `POST_RESTART_SCRIPT` | `--post-restart-script` | *(empty)* | Path to an executable script invoked after a container restart succeeds. |

---

## Building from Source

This project includes a modular `Makefile` supporting local Go builds, Wolfi `.apk` packaging via **Melange**, and multi-arch OCI image builds via **Apko**.

```bash
# Build local binary (use STATIC=true for CGO_ENABLED=0)
make build

# Build multi-arch Wolfi .apk packages (x86_64, aarch64)
make package ARCHS=x86_64,aarch64

# Build local multi-arch OCI tarball (set LOAD_IMAGE=true to load into Docker/Podman)
make image VENDOR=contoso LOAD_IMAGE=true

# Run local container integration tests via Compose
make test

# Publish multi-arch OCI image to registry
make publish VENDOR=contoso TAGS="latest 0.1.0"
```

---

## License

This project is licensed under the **GNU General Public License v3.0** (`GPL-3.0-only`). See the [LICENSE](LICENSE.md) file for details.
