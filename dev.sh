#!/usr/bin/env bash
# Dev mode: run the backend (:8790) + traffic proxy (:8791) together with the frontend next dev.
# The frontend reverse-proxies /api to the backend; Ctrl-C exits everything.
#
# For the single-binary mode (frontend embedded), see the "Single binary" section of the README; it does not use this script.
set -euo pipefail
cd "$(dirname "$0")"

# On exit, kill all child processes in this process group (backend + frontend).
cleanup() { kill 0 2>/dev/null || true; }
trap cleanup EXIT INT TERM

# Backend (plain go run, frontend not embedded); the concurrent work agent count is configured under "System Settings".
go run ./cmd/virusai -addr 127.0.0.1:8790 -proxy 127.0.0.1:8791 &

# Frontend hot reload (Next dev server, /api reverse-proxied to :8790).
( cd web && npm run dev ) &

echo "[dev] backend :8790 / proxy :8791 / frontend (Ctrl-C to exit)"
wait
