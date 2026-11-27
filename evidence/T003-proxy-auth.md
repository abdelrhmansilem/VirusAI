# T003 — Spike decision: Chromium Proxy-Authorization from proxy URL userinfo

See full write-up: desktop/scripts/spike-proxy-auth.md

Verdict: UNVERIFIED.

Harness: D:\Temp\opencode\spike\main.js (throwaway, not in repo), Electron 45.3.3.
No run completed an attributed request; `session.setProxy` never resolved in the
observed runs, so `Proxy-Authorization` was never captured. Do not rely on
Chromium emitting it. Recommended fallback: per-task loopback listener (attribution
by destination port).

No production code changed for this spike.