# Security Policy — VirusAI

## Supported Versions

VirusAI is an autonomous, AI-driven security engineering and penetration testing IDE. Security fixes are applied to the active `main` release line.

| Version | Supported | Description |
| --- | --- | --- |
| 0.2.x (beta) | :white_check_mark: | Current beta line (engine `0.2.0-beta`, desktop `0.2.0-beta.1`) |
| 0.1.x (beta) | :x: | Superseded by 0.2.x; upgrade before reporting |

---

## Vulnerability Disclosure Program (VDP — Unpaid)

**Anyone is welcome to review the VirusAI source code and hunt for security vulnerabilities.**

> [!IMPORTANT]
> **This is a voluntary, unpaid Vulnerability Disclosure Program (VDP).**
> VirusAI does **not** offer cash bounties, monetary rewards, or paid bug bounties.
> Valid reports receive maintainer acknowledgment and, if you wish, public credit in release notes or the corresponding GitHub Security Advisory after a fix is shipped.

### Scope

- **In scope:** The VirusAI codebase in this repository (Go core engine, embedded PostgreSQL/pgkit integration, recording proxy, agent/guard/scope-gate enforcement, REST/SSE/WebSocket APIs, Next.js web UI, and Electron desktop shell).
- **Out of scope:**
  - Third-party targets, services, or infrastructure not owned by you.
  - Other users' VirusAI deployments.
  - Automated DoS/flooding, spam, or social engineering against maintainers or GitHub infrastructure.
  - Reports based solely on theoretical issues or outdated dependencies without a realistic impact or path to reachability (though dependency bumps are always welcome as pull requests).
  - Self-inflicted risk from running offensive tooling against targets without authorization.

### Rules of Engagement & Safe Harbor

When testing VirusAI:

1. **Test only your own local instance** and assets you own or are explicitly authorized to test.
2. **Do not access, modify, or exfiltrate** data belonging to other people.
3. **Do not disclose vulnerabilities publicly** before maintainers have had a reasonable opportunity to investigate and release a fix.
4. **Act in good faith:** avoid destructive actions, denial-of-service attacks, or unnecessary noise.

Good-faith security research that follows these guidelines is welcomed and appreciated by the project.

### How to Report a Security Vulnerability

- **Do not open a public GitHub issue or pull request** containing exploit details or sensitive findings.
- Submit a confidential report via **[GitHub Private Vulnerability Reporting / Security Advisories](https://github.com/abdelrhmansilem/VirusAI/security/advisories/new)**.
- Include:
  - Affected component, file path(s), and version/commit hash.
  - Clear, minimal reproduction steps or proof-of-concept.
  - Impact assessment (what boundary is crossed and under what conditions).
  - Optional: suggested remediation or credit name/handle if you want acknowledgment after the fix.

Because VirusAI is a community-maintained open-source project, triage and remediation happen on a **best-effort** basis (we aim to acknowledge reports promptly and prioritize confirmed high-severity issues).

---

## Security Model & Boundaries

VirusAI is designed around defense-in-depth for local, operator-controlled offensive security workflows:

1. **Fail-Closed Scope Gate:**
   - Network egress from agents, tools, and the embedded browser passes through the recording proxy (`127.0.0.1:8791`).
   - Tasks with no declared scope admit no targets; out-of-scope requests are dropped with HTTP `403 Forbidden` before dialing.
   - Human-approved pins never override an empty or out-of-scope task definition.

2. **Loopback & SSRF Isolation:**
   - The engine, proxy, and embedded PostgreSQL cluster (`127.0.0.1:8792`) bind to loopback by default.
   - Outbound dialers and browser-view handlers enforce scheme checks, private/loopback/link-local (`169.254.169.254`) blocking, and redirect validation.
   - Cross-origin CORS defaults exclude unrelated local dev ports (such as `:3000`); separate dev servers must opt in explicitly via `VIRUSAI_CORS_ORIGINS`.

3. **Credential, Session & Transport Hardening:**
   - Project secrets, LLM API keys, and task credentials are encrypted at rest using AES-256-GCM (`enc:v1:`).
   - Session tokens use HttpOnly `SameSite=Strict` cookies (`__Host-` over TLS). `?token=` query authentication is restricted to an explicit allowlist of SSE/WebSocket routes that cannot send an `Authorization` header.
   - Login spends a bcrypt comparison even on unknown usernames to prevent timing-based account enumeration.
   - Changing the operator password keeps the settings hash and `users` table consistent and immediately revokes issued JWTs.
   - Model-listing clients refuse cross-origin redirects so API keys (`Authorization` / `x-api-key`) are never forwarded to another host.
   - Newly generated recording-proxy root CAs use RSA-3072.

4. **Desktop & Filesystem Isolation:**
   - The Electron shell runs with `contextIsolation: true`, `nodeIntegration: false`, and strict IPC validation.
   - The Files pane (`FsBridge`) resolves symlinks across ancestor directories on missing paths and renames so workspace symlinks cannot escape the project root.
