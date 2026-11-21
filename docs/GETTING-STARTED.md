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
