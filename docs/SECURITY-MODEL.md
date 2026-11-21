# VirusAI Security Model & Defense Architecture

VirusAI is designed as an offensive-security automation platform with strict defense-in-depth boundaries to protect the operator, the host system, and target scopes.

---

## 1. Fail-Closed Target Scope Gate

Every network action initiated by VirusAI—including:
- AI Planner / Worker HTTP tools (`WebFetch`, `curl`, `wget`)
- In-app interactive Browser
- Security Intercept Proxy

is subjected to the **Scope Gate** (`traffic/scope_gate.go` & `intercept/target_gate.go`).

### Operational Rules:
1. **Explicit Scope Allowlist:** Outbound connections are only permitted to domains/IPs explicitly pinned in the active Task Scope or Project Configuration.
2. **Fail-Closed on Unbound Egress:** Any connection to an unapproved host is terminated with `403 Forbidden` and logged as an out-of-scope violation.
3. **Task-Attributed Scoping:** When multiple tasks run simultaneously, each network request carries task attribution (`X-VirusAI-Task`), preventing cross-task scope pollution.
4. **Human Target Approvals (default on):** The proxy scope gate and the agent **target approval gate** are two distinct controls. The approval gate (`intercept/target_gate.go`) holds every agent tool call that names a target no pin covers until a human approves it; the approval pins the resolved addresses for the task until revoked. New tasks and conversations start with the gate **on** — an explicit opt-out is logged as an audited waiver. A task that declares its own scope rows keeps them authoritative: an approval click cannot widen a declared scope.

---

## 2. SSRF Protection & Loopback Isolation

To prevent pivot attacks and inadvertent cloud credential harvesting:
1. **Target Dial Guards:** Notification webhooks and egress dialers guard against resolved IPs matching:
   - Cloud instance metadata (`169.254.169.254`)
   - Loopback ranges (`127.0.0.0/8`, `::1`)
   - Private intranet subnets (RFC 1918) unless explicitly enabled in lab testing mode.
2. **Dedicated PostgreSQL Isolation:** The embedded database binds exclusively to `127.0.0.1:8792`. External network interfaces are rejected at the TCP socket layer.

---

## 3. Cryptographic Storage & Key Lifecycle

1. **Secrets Encryption:**
   - LLM provider API keys, webhook URLs, and stored credentials are encrypted in PostgreSQL using **AES-256-GCM** with nonce randomization (`enc:v1:`).
2. **Instantaneous JWT Revocation:**
   - Password changes immediately rotate the auth epoch/key version, revoking all existing tokens across all devices.
3. **Fail-Safe Workspace Containment:**
   - File manipulation tools are strictly sandboxed within the project workspace directory to prevent arbitrary directory traversal (`../`).
