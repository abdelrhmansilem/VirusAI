# Test Fixtures for Context System

This directory contains test fixtures for the Project Context (015) feature testing.

## Directory Structure

- `workspace/` - Mock workspace root with representative documentation
- `malformed/` - Invalid markdown files for error handling tests
- `expected/` - Expected output from parsing operations

## Test Workspace Layout

```
workspace/
  PRD.md                          # Full-size realistic PRD
  README.md                       # Complete README with diagrams
  .kiro/specs/
    feature-001/
      requirements.md
      design.md
    feature-002/
      requirements.md
  architecture/
    system-overview.md
    api-contracts.md
  skills/
    test-skill-1/README.md
    test-skill-2/skill.json
```

## Malformed Test Cases

```
malformed/
  bad-headings.md                # Invalid markdown syntax
  oversized.md                   # >500KB file
  missing-prd/                   # Directory without PRD.md
  permission-denied.md           # File with restricted permissions (manual test)
```

## Usage

Test files are loaded by test suites in the context package:

```go
testWorkspaceRoot := "testdata/workspace"
loader := NewContextLoader(testWorkspaceRoot)
index, err := loader.Load()
```
