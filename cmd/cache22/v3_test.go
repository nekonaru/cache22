package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nekonaru/cache22/internal/store"
)

func TestStorageCheckCommand(t *testing.T) {
	t.Setenv("CACHE22_WEBHOOK_URL", "")
	if err := runStorageCommand("check", nil); err != nil {
		t.Fatal(err)
	}
}

func TestBackupAndRestoreCommand(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "cache22.db")
	b, err := store.NewBolt(db, 0)
	if err != nil {
		t.Fatal(err)
	}
	err = b.Put(store.Drop{
		ID:        "testid",
		Payload:   "cGF5bG9hZA",
		Kind:      "text",
		ExpiresAt: time.Now().Add(time.Hour),
		CreatedAt: time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(dir, "backup.db")
	if err := runStorageCommand("backup", []string{db, backup}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(backup); err != nil || info.Size() == 0 {
		t.Fatalf("backup missing: %v", err)
	}
	restored := filepath.Join(dir, "restored.db")
	if err := runStorageCommand("restore", []string{backup, restored}); err != nil {
		t.Fatal(err)
	}
	r, err := store.NewBolt(restored, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, ok := r.Consume("testid", time.Now()); !ok {
		t.Fatal("restored database lost the drop")
	}
}

func TestStorageCommandUsage(t *testing.T) {
	for _, tc := range []struct {
		cmd  string
		args []string
	}{
		{"backup", nil},
		{"restore", []string{"only-one"}},
		{"unknown", nil},
	} {
		if err := runStorageCommand(tc.cmd, tc.args); err == nil {
			t.Fatalf("%s %v must fail", tc.cmd, tc.args)
		}
	}
}
