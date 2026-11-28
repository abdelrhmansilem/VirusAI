# 015 verify — G-scope (path escape matrix + one resolver)

Date: 2026-11-28 @ ebf32f3.

The 8-payload escape matrix is refused by safeJoin, the agent fs_* tools, the
legacy workspace tools (transitively through wsResolve) and the HTTP surface —
with the identical message (`access denied: path escapes workspace root`).

```
$ go test ./server -run 'TestFSToolsEscapePayloads' -count=1 -v
--- PASS: TestFSToolsEscapePayloads (0.06s)  (45 subtests: 9 payloads x 5 tools)

$ go test ./server -run 'TestWorkspaceEscapeMatrixHTTP' -count=1 -v
--- PASS: TestWorkspaceEscapeMatrixHTTP (0.04s)
    --- PASS: absolute_unix / absolute_windows / parent / nested_parent /
        device_prefix_question / device_prefix_dot / encoded_traversal /
        encoded_double_dot / nul_byte

$ go test ./server -run 'TestSafeJoinEscapePayloads' -count=1
--- PASS (8 payloads incl. real symlink escape on this host)
```

One resolver (FR-006): `wsResolve` now routes through `workspaceRootFor` +
`safeJoin` (server/workspace.go:34); the sentinel proof pins one absolute path
across HTTP API, legacy tools, fs tools and Bash cwd:

```
$ go test ./server -run 'TestWorkspaceFourSurfaceSentinel|TestWorkspaceRootIsResolverRoot' -count=1
--- PASS both
```
