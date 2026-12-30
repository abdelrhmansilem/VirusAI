# Contributing to VirusAI

Thank you for your interest in contributing to VirusAI! We welcome bug reports, fixes, documentation updates, tests, and responsible security research.

> **Security issues:** Never open a public issue or pull request for a security vulnerability. Follow our [unpaid Vulnerability Disclosure Program (VDP)](SECURITY.md) and submit a confidential report via GitHub Security Advisories.

---

## Getting Started

### Prerequisites

- **Go 1.26+**
- **Node.js 20+** and **npm**
- **PostgreSQL 16** (optional for some tests; `pgkit` automatically checks `VIRUSAI_PG_HOME`, a bundled `pgsql/` directory next to the executable, `PATH`, and standard OS install paths)

### Clone & Build

```bash
git clone https://github.com/abdelrhmansilem/VirusAI.git
cd VirusAI
```

- **Web UI (`web/`):**
  ```bash
  cd web
  npm install
  npm run check
  npm run build:static
  ```
- **Go core engine:**
  ```bash
  go build ./...
  # With embedded web UI:
  go build -tags embedui -o virusai ./cmd/virusai
  ```
- **Desktop shell (`desktop/`):**
  ```bash
  cd desktop
  npm install
  npm run build
  ```

---

## Before Opening a Pull Request

1. **Keep changes focused** — one logical fix or feature per PR.
2. **Format and check Go code:**
   ```bash
   gofmt -l .
   go vet ./...
   go test ./...
   ```
3. **Check Web / Desktop changes (if touched):**
   - `web/`: `npm run check` and `npm run build:static`
   - `desktop/`: `npm run build` (and `npm test` if touching main-process helpers)
4. **Never commit secrets or runtime state** — do not commit API keys, `jwt.key`, `secret.key`, `data/`, or local PostgreSQL clusters.
5. **Preserve safety boundaries** — changes to `intercept/`, `guard/`, `egress/`, `server/auth.go`, or `desktop/src/main/fsbridge.ts` must maintain fail-closed scope enforcement and include tests covering refusal/failure paths.
6. **Follow the spec workflow** when working on a `specs/` phase — keep `tasks.md` honest and include tests proving each requirement.

---

## Pull Request Process

- Branch from `main` using a descriptive name (`feat/...`, `fix/...`, `docs/...`, `test/...`).
- Write a clear PR description explaining **what changed**, **why**, and **how you verified it**.
- Ensure all CI checks pass (or note clearly if a failure is an unrelated baseline environment issue).

---

## Licensing

By contributing to VirusAI, you agree that your contributions will be licensed under the same license as the project: **GNU Affero General Public License v3.0 (AGPL-3.0)** (see [LICENSE](LICENSE)).
