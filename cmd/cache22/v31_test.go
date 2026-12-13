package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	bolt "go.etcd.io/bbolt"

	"github.com/nekonaru/cache22/internal/store"
)

func writeTestDB(t *testing.T, dir string) string {
	t.Helper()
	db := filepath.Join(dir, "cache22.db")
	b, err := store.NewBolt(db, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Put(store.Drop{
		ID:        "testid",
		Payload:   "cGF5bG9hZA",
		Kind:      "text",
		ExpiresAt: time.Now().Add(time.Hour),
		CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestVerifyCommand(t *testing.T) {
	dir := t.TempDir()
	db := writeTestDB(t, dir)
	n, err := verifyDatabase(db)
	if err != nil || n != 1 {
		t.Fatalf("verify = %d, %v", n, err)
	}
	if err := runStorageCommand("verify", []string{db}); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "bad.db")
	if err := os.WriteFile(bad, []byte("this is not a bbolt database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyDatabase(bad); err == nil {
		t.Fatal("garbage file must fail verification")
	}
	empty := filepath.Join(dir, "empty.db")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyDatabase(empty); err == nil {
		t.Fatal("empty file must fail verification")
	}
}

func TestVerifyRejectsCorruptRecord(t *testing.T) {
	dir := t.TempDir()
	dbPath := writeTestDB(t, dir)
	db, err := bolt.Open(dbPath, 0o600, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("drops")).Put([]byte("broken"), []byte("not json"))
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyDatabase(dbPath); err == nil {
		t.Fatal("corrupt record inside a valid DB must fail verification")
	}
}

func TestVerifyRejectsForeignDB(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "foreign.db")
	db, err := bolt.Open(path, 0o600, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Update(func(tx *bolt.Tx) error {
		_, err := tx.CreateBucket([]byte("other"))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyDatabase(path); err == nil {
		t.Fatal("foreign DB without cache22 buckets must fail verification")
	}
}

func TestRestoreRejectsGarbage(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.db")
	if err := os.WriteFile(bad, []byte("nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "out.db")
	if err := runStorageCommand("restore", []string{bad, dst}); err == nil {
		t.Fatal("restore of garbage must fail")
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatalf("dst must not exist, stat err = %v", err)
	}
}
