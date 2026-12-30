---
owner: 022 implementation
created: 2026-12-30
status: green
---

# G-auth

Gate question (plan §Gates): does a run with no usable scope refuse before it
starts, with its own exit code, and does a bypass flag not exist?

Binary built from this branch (`go build -o /tmp/virusai ./cmd/virusai`).

## No scope file

```
$ /tmp/virusai scan --scope /nope.yml --profile 1 --budget-tokens 1 --budget-turns 1 --timeout 1m --run-dir /tmp/o1
virusai scan: scope refused (FR-001 (scope file)): scope file /nope.yml does not exist
exit 4
```

The refusal happens before the database is touched: nothing is started, nothing is
created, and the message names the requirement (FR-001) rather than only the file.

## A flag that would skip validation

```
$ /tmp/virusai scan --skip-validation
flag provided but not defined: -skip-validation
virusai scan: flag provided but not defined: -skip-validation
exit 1
```

The flag set is closed. `TestNoBypassFlag` names six bypass-shaped flags and
asserts each is unknown, so this test fails first if one is ever added.

## Unknown scope syntax

```
$ /tmp/virusai scan --scope <file with "excludes:" misspelt> ...
virusai scan: scope refused (FR-001 (scope file)): <path>: the scope file is not valid YAML or JSON: ...
exit 4
```

A misspelt key is an error rather than an ignored field, because an ignored
`exclude` would leave a host in scope that its author had taken out.
