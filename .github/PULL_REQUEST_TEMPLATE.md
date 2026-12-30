## Summary

<!-- What changed and why? -->

## Verification

- [ ] `gofmt -l .` is clean (if Go files changed)
- [ ] `go vet ./...` passes (if Go files changed)
- [ ] Relevant tests added/updated and passing
- [ ] `web/`: `npm run check` passes (if web files changed)
- [ ] `desktop/`: `npm run build` passes (if desktop files changed)
- [ ] No secrets, keys, or local runtime files (`data/`, `keys/`) committed
- [ ] Security boundaries preserved (`intercept/`, `guard/`, `egress/`, auth, `fsbridge.ts`)

## Related Issues / Specs

<!-- e.g. Fixes #123 or specs/019-hunting-methodology T0xx -->
