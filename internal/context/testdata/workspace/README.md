# Test VirusAI Project

## Overview

VirusAI is a sovereign offensive security workspace consolidating penetration testing tools into a unified platform.

## System Architecture

The system consists of three primary layers:

1. **Presentation Layer**: Desktop Shell (Electron) and Web Dashboard (Next.js)
2. **Business Logic Layer**: Core Engine (Go) with embedded agent runtime
3. **Data Layer**: Embedded PostgreSQL 16 and Security Proxy

## Core Subsystems

### Tri-Pane IDE

Integrated development environment with code editor, file browser, and preview pane for developing offensive security tools and exploits.

### Interceptor Proxy

HTTP/HTTPS intercepting proxy with request/response modification, SSL certificate management, and scope-based filtering.

### Multi-Shell Terminal Manager

Terminal multiplexer supporting multiple shell sessions (bash, PowerShell, SSH) with session persistence and logging.

### Omni AI Agent HUD

AI-powered assistant interface providing natural language interaction for reconnaissance, exploitation, and reporting tasks.

## Quick Start

```bash
# Start the Core Engine
./start.sh

# Launch Desktop Shell
./run-desktop.bat

# Access Web Dashboard
# Navigate to http://localhost:8790
```

## Architecture Diagrams

### Component Communication

```
Desktop Shell ─REST/WS─→ Core Engine ─PostgreSQL─→ Database
                              │
                              └─HTTP─→ Security Proxy ─→ Internet
```

## Project Structure

```
VirusAI/
  cmd/              - Command-line entry points
  server/           - HTTP server and API handlers
  agent/            - AI agent runtime
  db/               - Database models and migrations
  intercept/        - Proxy implementation
  skills/           - Pre-built offensive security modules
  desktop/          - Electron shell application
  web/              - Next.js web dashboard
```

## Development

### Prerequisites

- Go 1.22+
- Node.js 20+
- PostgreSQL 16

### Build

```bash
# Build Core Engine
go build -o virusai cmd/virusai/main.go

# Build Desktop Shell
cd desktop && npm run build
```

## Testing

```bash
# Run unit tests
go test ./...

# Run integration tests
go test -tags=integration ./...
```
