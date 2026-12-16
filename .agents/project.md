# `.agents/project.md` — `selfheal` Architecture, Threat Model & Verification Gates

This document captures repository-specific architectural boundaries, security invariants, build pipelines, and handover checks for **`selfheal`**. It supplements [`AGENTS.md`](../AGENTS.md) and [`.agents/index.md`](index.md).

---

## 1. Project Overview & Runtime Architecture

`selfheal` is a lightweight Go daemon (`https://github.com`) that monitors Docker/Moby containers reporting an `unhealthy` health check status, restarts eligible containers gracefully, and dispatches bounded asynchronous notifications or post-restart hooks.

### Repository Layout
- `main.go` — CLI entrypoint, `SIGINT`/`SIGTERM` signal loop, log file setup, Unix socket preflight validation, pass-through command execution, and `//go:embed` `.po` translation loader.
- `internal/selfheal/config.go` — CLI flag and environment variable parsing, validation, and TLS client setup.
- `internal/selfheal/healer.go` — Docker/Moby API polling, label/state filtering (`autoheal`, `autoheal.stop.timeout`), and container restart workflow.
- `internal/selfheal/notify.go` — Bounded asynchronous notification workers for `WEBHOOK_URL`, `APPRISE_URL`, and `POST_RESTART_SCRIPT`.
- `internal/selfheal/i18n.go` — Active locale detection (`--locale`, `SELFHEAL_LOCALE`, `LC_ALL`, `LANG`) and translator wiring.
- `locales/` — Translation template (`selfheal.pot`), Brazilian Portuguese catalog (`pt_BR.po`), and extraction helper (`update.sh`).
- `man/selfheal.1` — `groff`/`troff` manual page.
- `make/` — Modular GNU Make recipes (`functions.mk`, `engine.mk`, `gomodule.mk`, `melange.mk`, `apko-build.mk`, `apko-publish.mk`, `test.mk`).
- `.packaging/` — Wolfi APK recipe (`.packaging/wolfi/selfheal.yaml`) and Apko OCI image recipe (`.packaging/container/selfheal.apko.yml`).
- `tests/compose.yml` — Headless Docker/Podman Compose integration test fixture.

---

## 2. Threat Model & Security Boundaries

### Trust Boundaries & Privilege Separation
1. **Docker/Moby Daemon Socket (`/var/run/docker.sock`):**
   - Access to the container engine socket grants effective root-equivalent control over the host.
   - `main.go` enforces fail-closed validation (`validateUnixSocket`) before entering the polling loop, verifying that the target path exists and is a true Unix domain socket (`os.ModeSocket`).
   - In containerized deployments, `selfheal` requires either `user: "0:0"` or `--group-add` matching the host `docker` socket GID (`0660`). Never grant `CAP_SYS_ADMIN` or `--privileged` to the runtime `selfheal` container.
2. **Remote Daemon TLS (`tcp://` / `tcps://`):**
   - TLS connections enforce **TLS 1.2+** (`tls.VersionTLS12`) minimum.
   - `--insecure-tls` skips certificate verification and must only be used in isolated local testing; never enable it by default.
3. **Post-Restart Hook Execution (`POST_RESTART_SCRIPT`):**
   - Subject to **CWE-78 (OS Command Injection)** if untrusted inputs or unvalidated paths are executed.
   - `POST_RESTART_SCRIPT` must be validated as an existing, regular executable file before invocation, executed directly without invoking an intermediate shell (`sh -c`), and bounded by strict execution timeouts.
4. **Outbound Notifications (`WEBHOOK_URL` / `APPRISE_URL`):**
   - Subject to **CWE-400 (Uncontrolled Resource Consumption)** if slow endpoints stall the healing loop.
   - All notification dispatches must run asynchronously with bounded worker concurrency and strict HTTP client timeouts so unresponsive webhooks never block container recovery.
   - `selfheal` invokes Apprise exclusively as a remote HTTP client (`APPRISE_URL` pointing to an Apprise API endpoint); do not bundle Python or the `apprise` CLI into the OCI image.

### Filesystem & Permissions Hygiene
- **Log File (`SELFHEAL_LOG_FILE` / `--log-file`):** Must be created/opened with `0600` (`O_CREATE|O_WRONLY|O_APPEND`) so container metadata or operational logs are not world-readable.
- **Ephemeral Signing Keys (`$(BUILD_DIR)/pki/`):** Melange signing keys (`melange.rsa`) are generated inside `build/pki/` (with `0700` directory permissions) and destroyed on `make clean`. Never commit keys or store them in `~/.cache`.
- **OCI Image Filesystem:** The Wolfi image built via `apko` is distroless (`~3.3 MB` compressed, no shell). Preserve `/etc/apk` and `/var/lib/db/sbom` in the built image so external vulnerability scanners (Trivy, Grype, Docker Scout) can audit installed packages.

---

## 3. Go & Build Conventions

- **File Headers:** All Go source files (`*.go`), shell scripts (`*.sh`), and Makefiles (`Makefile`, `make/*.mk`) must include `@file`, `@brief`, `SPDX-FileCopyrightText: 2026 Christian Tosta`, and `SPDX-License-Identifier: GPL-3.0-only`.
- **Data & Config Files:** `.yaml`, `.yml`, `.toml`, `.po`, and `.pot` files must NOT contain inline SPDX comment headers; declare their licensing in `REUSE.toml`.
- **Dynamic Version Injection:** Build version is resolved from Git tags in `Makefile` (`VERSION`) and injected into the Go binary via `-ldflags "-s -w -X main.version=$(VERSION)"` (and via `__VERSION__` substitution in `.packaging/wolfi/selfheal.yaml` and `.packaging/container/selfheal.apko.yml`).
- **i18n Catalogs:** `.po` files in `locales/` are embedded into the binary via `//go:embed locales/*.po` in `main.go`. Do not install `.po` files separately into `/usr/share/locale` in packaging recipes.

---

## 4. Verification & Handover Checklist

Before considering any change ready for commit or Pull Request, run the full verification sequence:

1. **Go Formatting, Vet & Unit Tests:**
   ```bash
   gofmt -l .
   go vet ./...
   go test -race ./...
   ```
2. **Local Binary Build:**
   ```bash
   make build
   ./build/selfheal --version
   ```
3. **REUSE / SPDX Licensing Audit:**
   ```bash
   reuse lint
   ```
4. **Multi-Arch Packaging & Container Integration Tests** *(whenever `Makefile`, `make/*.mk`, `.packaging/**`, or runtime container behavior is modified)*:
   ```bash
   make check
   make image LOAD_IMAGE=true
   make test
   ```
5. **Documentation Sync:**
   - Ensure any added/changed CLI flags, environment variables, or container labels are updated identically across `internal/selfheal/config.go`, `README.md`, `man/selfheal.1`, and `locales/selfheal.pot`.
