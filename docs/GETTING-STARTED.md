# Getting Started with VirusAI

This guide covers building, running, and configuring VirusAI on your local machine.

---

## 1. Prerequisites

- **OS:** Windows 10/11 64-bit, Linux x86_64, or macOS.
- **Go:** Go 1.26 or newer (go.mod pins 1.26)..
- **Node.js:** Node.js 18+ and `pnpm` or `npm` (only required for developing the frontend).
- **PostgreSQL CLI tools:** `initdb` and `postgres` (shipped or available on system).

---

## 2. Quick Start (Development Mode)

### Step 1: Start the Backend Engine
From the `VirusAI` root directory:
```powershell
go run ./cmd/virusai
```
The engine will:
1. Initialize or adopt the PostgreSQL cluster on `127.0.0.1:8792`.
2. Apply database migrations automatically.
3. Start the Security Recording Proxy on `127.0.0.1:8791`.
4. Start the HTTP API engine on `127.0.0.1:8790`.

### Step 2: Start the Next.js Frontend
In a separate terminal:
```powershell
cd web
npm install
npm run dev
```
Open `http://localhost:3000` in your browser.

---

## 3. Production Build (Standalone Executable)

To build a zero-dependency executable that embeds the entire web UI:

```powershell
# 1. Build the static web assets
cd web
node scripts/build-static.mjs

# 2. Build the binary with embedded assets
cd ..
go build -tags embedui -o virusai.exe ./cmd/virusai
```

Run `virusai.exe` directly:
```powershell
.\virusai.exe
```
The application will launch and serve the entire UI directly on `http://127.0.0.1:8790`.

---

## 4. Default Ports & Endpoints

| Port | Service | Description |
|---|---|---|
| **8790** | VirusAI Engine & UI | Main application, REST APIs, SSE streams |
| **8791** | Intercept Proxy | HTTP/HTTPS recording proxy & scope gate |
| **8792** | PostgreSQL Database | Internal relational database |
| **3000** | Next.js Dev Server | Active only during UI development mode |

---

## 5. First-Time Setup & Authentication

1. Navigate to `http://127.0.0.1:8790` (or `http://localhost:3000` in dev).
2. Follow the setup wizard to create your admin password.
3. Default username is **VirusAI**.
4. Configure your preferred LLM provider API keys (OpenAI, Anthropic, OpenRouter, or local Ollama).

---

## 6. Container Image: Bundled Tools and Runtime Egress

The container image ships the recon and scanning tools the skills call (`nuclei`, `httpx`, `subfinder`, `katana`, `ffuf`, `dalfox`, `sqlmap`, `bbot`, `trivy`, `interactsh-client`, `hurl`), each pinned to a version and verified against its release checksums at build time.

`trivy` is the one tool whose data is **not** baked in: its vulnerability database is refreshed every couple of days, so it is fetched at run time from `ghcr.io` into `TRIVY_CACHE_DIR` (default `$HOME/.cache/trivy`).

- **First scan needs egress** to `ghcr.io`. If it cannot reach it, `trivy` exits with code **3** and says the database is unavailable. It never returns an empty report, because an empty report reads as "no vulnerabilities" and would be wrong.
- **Closed or air-gapped environments:** mount a directory that already holds the database at the cache path, so trivy uses it instead of downloading:

  ```bash
  docker run -v /srv/trivy-cache:/root/.cache/trivy ...
  # or point elsewhere:
  docker run -e TRIVY_CACHE_DIR=/cache -v /srv/trivy-cache:/cache ...
  ```

  Populate that directory once from a machine with egress using `trivy image --download-db-only`, then copy it across.
- **`interactsh-client` needs egress too.** By default it registers with the public interactsh servers (`oast.pro,oast.live,oast.site,oast.online,oast.fun,oast.me`). In a closed environment point it at your own server with `interactsh-client -s https://your-server`, otherwise out-of-band confirmation of blind findings cannot work.
