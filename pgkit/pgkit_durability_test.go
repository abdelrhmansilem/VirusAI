package pgkit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureConfig_DurabilityDefault(t *testing.T) {
	tmpDir := t.TempDir()
	confPath := filepath.Join(tmpDir, "postgresql.conf")
	if err := os.WriteFile(confPath, []byte("# base postgresql config\n"), 0o644); err != nil {
		t.Fatalf("failed to write test conf: %v", err)
	}

	c := &Cluster{
		cfg: Config{
			DataDir: tmpDir,
			Port:    8792,
		},
	}

	if err := c.ensureConfig(); err != nil {
		t.Fatalf("ensureConfig failed: %v", err)
	}

	data, err := os.ReadFile(confPath)
	if err != nil {
		t.Fatalf("failed to read test conf: %v", err)
	}
	content := string(data)

	if !strings.Contains(content, "fsync = on") {
		t.Errorf("expected 'fsync = on' in config, got:\n%s", content)
	}
	if !strings.Contains(content, "synchronous_commit = on") {
		t.Errorf("expected 'synchronous_commit = on' in config, got:\n%s", content)
	}
	if !strings.Contains(content, "full_page_writes = on") {
		t.Errorf("expected 'full_page_writes = on' in config, got:\n%s", content)
	}
}

func TestEnsureConfig_AutoMigrateLegacyUnsafe(t *testing.T) {
	tmpDir := t.TempDir()
	confPath := filepath.Join(tmpDir, "postgresql.conf")
	legacy := `# VirusAI Performance & Instant-Start Settings
port = 8792
listen_addresses = '127.0.0.1'
max_connections = 100
fsync = off
synchronous_commit = off
full_page_writes = off
shared_buffers = 128MB
wal_writer_delay = 1000ms
checkpoint_timeout = 30min
`
	if err := os.WriteFile(confPath, []byte(legacy), 0o644); err != nil {
		t.Fatalf("failed to write legacy conf: %v", err)
	}

	c := &Cluster{
		cfg: Config{
			DataDir: tmpDir,
			Port:    8792,
		},
	}

	if err := c.ensureConfig(); err != nil {
		t.Fatalf("ensureConfig failed: %v", err)
	}

	data, err := os.ReadFile(confPath)
	if err != nil {
		t.Fatalf("failed to read test conf: %v", err)
	}
	content := string(data)

	if strings.Contains(content, "fsync = off") {
		t.Errorf("legacy 'fsync = off' was not migrated, got:\n%s", content)
	}
	if !strings.Contains(content, "fsync = on") {
		t.Errorf("expected 'fsync = on' after migration, got:\n%s", content)
	}
	if !strings.Contains(content, "synchronous_commit = on") {
		t.Errorf("expected 'synchronous_commit = on' after migration, got:\n%s", content)
	}
	if !strings.Contains(content, "full_page_writes = on") {
		t.Errorf("expected 'full_page_writes = on' after migration, got:\n%s", content)
	}
}
