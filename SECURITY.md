# Security Policy — VirusAI

## Supported Versions

VirusAI is an autonomous, AI-driven security engineering and penetration testing IDE. Security fixes are applied to the active `virusai` and `main` release branches.

| Version | Supported | Description |
|---|---|---|
| 0.2.x (beta) | :white_check_mark: | Current beta line (engine 0.2.0-beta, desktop 0.2.0-beta.1) |
| 0.1.x (beta) | :x: | Superseded by 0.2.x; upgrade before reporting |

---

## Security Model & Boundaries

1. **Fail-Closed Scope Gate:**
   - All network egress from agents, tools, and the embedded browser must pass through the Security Proxy (`127.0.0.1:8791`).
   - If a target domain is not explicitly defined in the active project/task scope, the request is immediately dropped (HTTP 403 Forbidden).

2. **Loopback & SSRF Isolation:**
   - In-app notification delivery directly guards target IP resolution, preventing link-local (`169.254.169.254`) and intranet SSRF pivoting.
   - The PostgreSQL cluster runs embedded on loopback (`127.0.0.1:8792`) and rejects external non-local connections.

3. **Credential & Secret Protection:**
   - Project secrets, LLM API keys, and task credentials are encrypted at rest using AES-256-GCM (`enc:v1:`).
   - Changing the operator password immediately revokes issued JWT tokens.

---

## Reporting a Security Vulnerability

If you discover a security vulnerability in VirusAI:
- **Do not open a public issue.**
- Submit a confidential report via GitHub Security Advisories or to the project maintainers.
- Provide clear reproduction steps, affected component, and environment details.
