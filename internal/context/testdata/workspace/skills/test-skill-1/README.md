# Test Skill 1: Mock Reconnaissance

## Description

A mock reconnaissance skill for testing the context system's skill metadata extraction.

## Entry Point

`test-skill-1.sh`

## Dependencies

- bash
- curl
- jq

## Usage Examples

```bash
# Run basic reconnaissance
./test-skill-1.sh --target example.com

# Run with verbose output
./test-skill-1.sh --target example.com --verbose
```

## Integration

This skill integrates with the VirusAI agent system via the standard skill interface.
