## Summary

- What changed and why?

## Verification Checklist

- [ ] `go vet ./...` and `go test -count=1 ./...` pass locally
- [ ] If `web/` changed: `cd web && npm run typecheck && npm run build` ran and updated `internal/web/dist/`
- [ ] No `fmt.Print*` added in `internal/` (MCP stdio framing purity preserved)
- [ ] Canonical docs (`docs/`, `README.md`) or embedded skills (`skills/`) updated if user-facing behavior changed
