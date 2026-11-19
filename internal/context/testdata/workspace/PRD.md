# Test Product Requirements Document

## System Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                    Desktop Shell (Electron 45)                  │
│  ┌───────────┐  ┌───────────┐  ┌───────────┐  ┌───────────┐   │
│  │ Tri-Pane  │  │ Intercept │  │ Terminal  │  │ Omni AI   │   │
│  │    IDE    │  │   Proxy   │  │  Manager  │  │    HUD    │   │
│  └─────┬─────┘  └─────┬─────┘  └─────┬─────┘  └─────┬─────┘   │
└────────┼──────────────┼──────────────┼──────────────┼─────────┘
         │              │              │              │
         └──────────────┴──────────────┴──────────────┘
                           │ (REST/WebSocket)
         ┌─────────────────┴─────────────────┐
         │                                   │
┌────────▼────────────────────────────────────────────────────────┐
│                  Core Engine (Go) :8790                         │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐         │
│  │   Business   │  │  API Server  │  │ Agent System │         │
│  │    Logic     │  │  (REST/WS)   │  │   Runtime    │         │
│  └──────┬───────┘  └──────┬───────┘  └──────┬───────┘         │
└─────────┼──────────────────┼──────────────────┼─────────────────┘
          │                  │                  │
          └──────────────────┴──────────────────┘
                           │
         ┌─────────────────┴─────────────────┐
         │                                   │
┌────────▼──────────┐          ┌────────────▼─────────┐
│ Embedded PG :8792 │          │ Security Proxy :8791 │
│   (Data Layer)    │          │  (Scope Gating)      │
└───────────────────┘          └──────────────────────┘
```

## Network Ports & Endpoints

| Port | Protocol | Service | Description |
|------|----------|---------|-------------|
| 8790 | HTTP/WS  | Core Engine API | Main REST API and WebSocket endpoint |
| 8791 | HTTP     | Security Proxy | Intercepting proxy with scope gate |
| 8792 | PostgreSQL | Database | Embedded PostgreSQL 16 cluster |

## Security & Defensive Boundaries

### Fail-Closed Target Scope Gate

Any connection to an unapproved host SHALL be blocked by default. The scope gate maintains a whitelist of approved targets and rejects all traffic to out-of-scope destinations.

**Principle**: Fail-closed by default - unauthorized traffic is blocked.

**Enforcement**: Traffic filtering at proxy layer with audit logging.

**Example**: Attempting to connect to example.com when only target.local is in scope results in connection rejection.

### SSRF Guards

All HTTP requests initiated by agents SHALL validate target URLs against the scope gate to prevent Server-Side Request Forgery attacks.

**Principle**: Never trust user-provided URLs without validation.

**Enforcement**: URL validation middleware checks against approved domains.

**Example**: Agent cannot request internal metadata endpoints (169.254.169.254) without explicit approval.

### Key Storage Encryption

All API keys and credentials SHALL be encrypted at rest using AES-256-GCM with the `enc:v1:` prefix format.

**Principle**: Never store secrets in plaintext.

**Enforcement**: Encryption layer in database persistence.

**Example**: `enc:v1:aGVsbG93b3JsZA==` format for stored credentials.

## Components

### Core Engine

The Core Engine is the central Go-based service handling all business logic, API requests, and agent orchestration. It exposes REST and WebSocket APIs on port 8790.

**Dependencies**: 
- Embedded PostgreSQL (8792) for data persistence
- Security Proxy (8791) for validated external requests

**Downstream Consumers**:
- Desktop Shell for UI interactions
- Web Dashboard for reporting

**Protocols**: REST, WebSocket, IPC

### Desktop Shell

Electron-based desktop application providing the primary user interface with tri-pane IDE, proxy workbench, and terminal manager.

**Dependencies**:
- Core Engine API (8790)

**Protocols**: REST, WebSocket

### Security Intercept Proxy

HTTP intercepting proxy with fail-closed scope gate enforcement on port 8791.

**Dependencies**:
- Core Engine for scope configuration

**Protocols**: HTTP, HTTPS with MITM
