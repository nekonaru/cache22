package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseCreateFlagsV3(t *testing.T) {
	cfg, err := parseCreateFlags([]string{"-shares", "3", "-threshold", "2", "--json", "-dry-run"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.shares != 3 || cfg.threshold != 2 || cfg.maxReads != 3 {
		t.Fatalf("shamir flags: %+v", cfg)
	}
	if !cfg.jsonOut || !cfg.dryRun {
		t.Fatalf("output flags: %+v", cfg)
	}
	for _, args := range [][]string{
		{"-shares", "3"},
		{"-shares", "2", "-threshold", "3"},
		{"-threshold", "2", "-passphrase", "x", "-shares", "2"},
	} {
		if _, err := parseCreateFlags(args); err == nil {
			t.Fatalf("expected error for %v", args)
		}
	}
}

func TestCompletionScripts(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		out := completionScript(shell)
		if !strings.Contains(out, "batch") || !strings.Contains(out, "completion") {
			t.Fatalf("%s completion is missing commands: %s", shell, out)
		}
	}
	if out := completionScript("unknown"); !strings.Contains(out, "unknown") {
		t.Fatal("unknown shell must be reported")
	}
}

func TestBatchInvalidInput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.jsonl")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runUtility("batch", []string{path}); err == nil {
		t.Fatal("invalid JSONL must fail")
	}
	good := filepath.Join(dir, "good.jsonl")
	if err := os.WriteFile(good, []byte(`{"text":"hello","dry_run":true}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runUtility("batch", []string{good}); err != nil {
		t.Fatal(err)
	}
}

func TestBatchShamirSetsMaxReads(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"abc","url":"http://example.test/d/abc","owner_token":"tok"}`))
	}))
	defer srv.Close()
	t.Setenv("CACHE22_SERVER", srv.URL)
	path := filepath.Join(t.TempDir(), "in.jsonl")
	line := `{"text":"hello","shares":3,"threshold":2}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runUtility("batch", []string{path}); err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 1 {
		t.Fatalf("requests = %d, want 1", len(bodies))
	}
	var req map[string]any
	if err := json.Unmarshal([]byte(bodies[0]), &req); err != nil {
		t.Fatal(err)
	}
	if req["max_reads"] != float64(3) {
		t.Fatalf("max_reads = %v, want 3", req["max_reads"])
	}
}

func TestPrintJSONShape(t *testing.T) {
	res := createResult{ID: "abc", URL: "http://x/d/abc", Links: []string{"link"}, OwnerToken: "token", Threshold: 2, Total: 3}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if out["id"] != "abc" || out["threshold"] != float64(2) || out["total"] != float64(3) {
		t.Fatalf("unexpected json: %s", b)
	}
}
