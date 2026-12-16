# Security Policy (`SECURITY.md`)

**Maintainer:** `<Author or Organization Name>` (`GH: @christiantosta` — <https://github.com>)

---

## 1. Supported Versions

Security updates and patches are provided only for the latest release and the active development branch (`main`). Older versions are not maintained.

| Version / Branch | Supported |
| :--- | :--- |
| Latest Release (`vX.Y.Z`) | :white_check_mark: Yes |
| `main` (active development) | :white_check_mark: Yes |
| Older Releases | :x: No |

---

## 2. Reporting a Vulnerability

**Please do NOT report security vulnerabilities through public GitHub issues, discussions, or pull requests.**

To report a vulnerability privately:
1. Navigate to the **Security** tab of this repository (`https://github.com<christiantosta>/selfheal/security`).
2. Click **"Report a vulnerability"** to open a private GitHub Security Advisory.
3. Include the following details to help reproduce and fix the issue quickly:
   - Affected component, file, or CLI flag;
   - Version/commit hash and target OS/architecture (`linux/amd64` or `linux/arm64`);
   - Step-by-step reproduction instructions or proof-of-concept (PoC);
   - Potential security impact (e.g., container escape, privilege escalation via Docker/Moby socket, command injection in post-restart hooks, or TLS bypass).

> **Fallback Contact:** If GitHub Private Vulnerability Reporting is unavailable, open a minimal public issue asking for a private contact channel **without disclosing any technical details of the flaw**.

---

## 3. Disclosure & Response Timeline
- **Initial Acknowledgment:** Within **5 business days** of receiving the report.
- **Triage & Fix:** Validated vulnerabilities are patched on a private branch, tested against regression suites, and released alongside a coordinated advisory.
- **Coordinated Disclosure:** We follow responsible disclosure practices and ask reporters to allow reasonable time for a patch and downstream distribution updates (e.g., Wolfi `.apk` packages and OCI container images) before public disclosure.

---

## 4. Security Architecture & Data Protection
- This project follows a **fail-closed** security posture, strict socket and executable validation (for Unix sockets and `POST_RESTART_SCRIPT`), TLS 1.2+ enforcement, and bounded asynchronous resource consumption.
- If a security incident or vulnerability involves personal data exposure, handling and notification procedures adhere to applicable data protection laws (including **LGPD** and **GDPR**).
