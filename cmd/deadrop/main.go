// Command deadrop is the Cache22 CLI.
//
//	echo "rahasia" | deadrop            # create a drop, print the link
//	deadrop -file secrets.zip          # create from a file
//	deadrop get https://host/d/ID#KEY # read (and burn) a drop
//
// The server only ever receives ciphertext. The key never leaves this
// process except inside the printed link's URL fragment (or stays wrapped
// under a passphrase in server-side meta).
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nekonaru/cache22/internal/crypt"
)

const pbkdf2Iterations = 600_000

var version = "dev" // stamped via -ldflags "-X main.version=…"

type cliConfig struct {
	server     string
	ttl        string
	maxReads   int
	files      []string
	passphrase string
	out        string
	shares     int
	threshold  int
	passPrompt bool
	jsonOut    bool
	dryRun     bool
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "deadrop:", err)
		os.Exit(1)
	}
}

func run() error {
	args := os.Args[1:]
	if len(args) > 0 && (args[0] == "status" || args[0] == "revoke" || args[0] == "extend" || args[0] == "rotate") {
		return runOwnerCommand(args[0], args[1:])
	}
	if len(args) > 0 && (args[0] == "batch" || args[0] == "config" || args[0] == "completion") {
		return runUtility(args[0], args[1:])
	}
	if len(args) > 0 && args[0] == "get" {
		return runGet(args[1:])
	}
	if len(args) > 0 && (args[0] == "help" || args[0] == "-h" || args[0] == "--help") {
		usage()
		return nil
	}
	if len(args) > 0 && (args[0] == "--version" || args[0] == "-version" || args[0] == "version") {
		fmt.Printf("deadrop %s\n", version)
		return nil
	}
	return runCreate(args)
}

func usage() {
	fmt.Fprintf(os.Stderr, `deadrop - Cache22 CLI (one-time secrets)

Usage:
  echo "secret" | deadrop [flags]     create a drop, print the link
  deadrop -file path [flags]         create from a file
  deadrop get <url> [-o file]        read (burn) a drop

Flags (create):
  -server URL        server base URL (env CACHE22_SERVER, default http://localhost:8080)
  -ttl 10m|1h|24h|7d expiry (default 1h)
  -max-reads N       max opens, 1-10 (default 1)
  -file PATH         read the secret from a file instead of stdin
  -passphrase PASS   wrap the key with a passphrase (env CACHE22_PASSPHRASE recommended)

The link's fragment (#…) is the decryption key. It is never sent to the server.
`)
}

// nextFlag returns the value following a flag at position i, never panicking.
func nextFlag(args []string, i int, name string) (string, error) {
	if i+1 >= len(args) {
		return "", fmt.Errorf("%s needs a value", name)
	}
	return args[i+1], nil
}

func parseCreateFlags(args []string) (cliConfig, error) {
	var c cliConfig
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-server":
			v, err := nextFlag(args, i, "-server")
			if err != nil {
				return c, err
			}
			i++
			c.server = v
		case "-ttl":
			v, err := nextFlag(args, i, "-ttl")
			if err != nil {
				return c, err
			}
			i++
			c.ttl = v
		case "-max-reads":
			v, err := nextFlag(args, i, "-max-reads")
			if err != nil {
				return c, err
			}
			i++
			var n int
			if _, err := fmt.Sscanf(v, "%d", &n); err != nil {
				return c, fmt.Errorf("-max-reads: %w", err)
			}
			c.maxReads = n
		case "-file":
			v, err := nextFlag(args, i, "-file")
			if err != nil {
				return c, err
			}
			i++
			c.files = append(c.files, v)
		case "-shares":
			v, err := nextFlag(args, i, "-shares")
			if err != nil {
				return c, err
			}
			i++
			if _, err := fmt.Sscanf(v, "%d", &c.shares); err != nil {
				return c, fmt.Errorf("-shares: %w", err)
			}
		case "-threshold":
			v, err := nextFlag(args, i, "-threshold")
			if err != nil {
				return c, err
			}
			i++
			if _, err := fmt.Sscanf(v, "%d", &c.threshold); err != nil {
				return c, fmt.Errorf("-threshold: %w", err)
			}
		case "-passphrase-prompt":
			c.passPrompt = true
		case "--json":
			c.jsonOut = true
		case "-dry-run":
			c.dryRun = true
		case "-passphrase":
			v, err := nextFlag(args, i, "-passphrase")
			if err != nil {
				return c, err
			}
			i++
			c.passphrase = v
		default:
			return c, fmt.Errorf("unknown flag %q", args[i])
		}
	}
	if c.server == "" {
		c.server = envOr("CACHE22_SERVER", "http://localhost:8080")
	}
	if c.ttl == "" {
		c.ttl = "1h"
	}
	if c.maxReads == 0 {
		c.maxReads = 1
	}
	if c.maxReads < 1 || c.maxReads > 10 {
		return c, fmt.Errorf("-max-reads must be 1-10")
	}
	if c.shares > 0 {
		if c.threshold < 2 || c.threshold > 10 || c.shares < c.threshold || c.shares > 10 {
			return c, fmt.Errorf("-shares/-threshold must satisfy 2 <= threshold <= shares <= 10")
		}
		c.maxReads = c.shares
	} else if c.threshold > 0 {
		return c, fmt.Errorf("-threshold requires -shares")
	}
	switch c.ttl {
	case "10m", "1h", "24h", "7d":
	default:
		return c, fmt.Errorf("-ttl must be one of 10m, 1h, 24h, 7d")
	}
	if c.passphrase == "" {
		c.passphrase = os.Getenv("CACHE22_PASSPHRASE")
	}
	if c.passPrompt {
		pass, err := readSecretLine("Passphrase: ")
		if err != nil {
			return c, err
		}
		c.passphrase = pass
	}
	if c.shares > 0 && c.passphrase != "" {
		return c, fmt.Errorf("-shares and passphrase are mutually exclusive")
	}
	return c, nil
}

type createResult struct {
	ID         string   `json:"id,omitempty"`
	URL        string   `json:"url,omitempty"`
	OwnerToken string   `json:"owner_token,omitempty"`
	Links      []string `json:"links,omitempty"`
	Threshold  int      `json:"threshold,omitempty"`
	Total      int      `json:"total,omitempty"`
	DryRun     bool     `json:"dry_run,omitempty"`
}

// createDrop encrypts locally and posts the ciphertext. Nothing here reads
// stdin, so batch mode can reuse it for every JSONL record.
func createDrop(cfg cliConfig, plaintext []byte, files []crypt.FileEntry, kind, name string) (createResult, error) {
	var res createResult
	key, err := crypt.GenerateKey()
	if err != nil {
		return res, err
	}
	var payload string
	if kind == "files" {
		payload, err = crypt.EncryptFiles(files, key)
	} else {
		payload, err = crypt.EncryptPayload(plaintext, kind, name, key)
	}
	if err != nil {
		return res, err
	}
	meta := map[string]any{"v": 1}
	usePass := cfg.passphrase != ""
	var shares []string
	if cfg.shares > 0 {
		shares, err = crypt.SplitKey(key, cfg.threshold, cfg.shares)
		if err != nil {
			return res, err
		}
		meta["shamir"] = map[string]any{"threshold": cfg.threshold, "total": cfg.shares}
		res.Threshold, res.Total = cfg.threshold, cfg.shares
	}
	if usePass {
		wrap, err := crypt.WrapKey(key, cfg.passphrase, pbkdf2Iterations)
		if err != nil {
			return res, err
		}
		meta["has_passphrase"] = true
		meta["pbkdf2"] = wrap
	}
	body, err := json.Marshal(map[string]any{
		"payload":   payload,
		"ttl":       cfg.ttl,
		"max_reads": cfg.maxReads,
		"kind":      kind,
		"meta":      meta,
	})
	if err != nil {
		return res, err
	}
	if cfg.dryRun {
		res.DryRun = true
		return res, nil
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Post(strings.TrimSuffix(cfg.server, "/")+"/api/drops",
		"application/json", bytes.NewReader(body))
	if err != nil {
		return res, fmt.Errorf("server unreachable: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusCreated:
	case http.StatusTooManyRequests:
		return res, errors.New("rate limited - slow down and retry")
	default:
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return res, fmt.Errorf("server returned %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var created struct {
		ID         string `json:"id"`
		URL        string `json:"url"`
		OwnerToken string `json:"owner_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		return res, fmt.Errorf("bad server response: %w", err)
	}
	res.ID, res.URL, res.OwnerToken = created.ID, created.URL, created.OwnerToken
	if cfg.shares > 0 {
		for _, share := range shares {
			res.Links = append(res.Links, created.URL+"#s."+share)
		}
	} else if !usePass {
		res.Links = []string{created.URL + "#" + crypt.EncodeKey(key)}
	} else {
		res.Links = []string{created.URL}
	}
	return res, nil
}

func printCreateResult(cfg cliConfig, res createResult) error {
	if res.DryRun {
		if cfg.jsonOut {
			return printJSON(res)
		}
		fmt.Println("dry run: no request sent")
		return nil
	}
	if cfg.jsonOut {
		return printJSON(res)
	}
	for _, link := range res.Links {
		fmt.Println(link)
	}
	if res.OwnerToken != "" {
		fmt.Fprintf(os.Stderr, "owner token (save it for status/revoke/extend): %s\n", res.OwnerToken)
	}
	return nil
}

func printJSON(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	fmt.Println(string(b))
	return nil
}

func runCreate(args []string) error {
	cfg, err := parseCreateFlags(args)
	if err != nil {
		return err
	}
	var plaintext []byte
	var files []crypt.FileEntry
	kind, name := "text", ""
	total := 0
	for _, path := range cfg.files {
		b, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		total += len(b)
		if total > 2<<20 {
			return errors.New("total file size exceeds 2 MB limit")
		}
		files = append(files, crypt.FileEntry{Name: baseName(path), Data: b})
	}
	if len(files) == 0 {
		b, err := io.ReadAll(io.LimitReader(os.Stdin, 64<<10+1))
		if err != nil {
			return err
		}
		if len(b) > 64<<10 {
			return errors.New("stdin exceeds 64 KB limit (use -file for files)")
		}
		plaintext = b
	} else if len(files) == 1 {
		kind, name = "file", files[0].Name
		plaintext = files[0].Data
	} else {
		kind = "files"
	}
	if len(plaintext) == 0 && len(files) == 0 {
		return errors.New("nothing to send (empty input)")
	}
	res, err := createDrop(cfg, plaintext, files, kind, name)
	if err != nil {
		return err
	}
	return printCreateResult(cfg, res)
}

func runGet(args []string) error {
	var out string
	var jsonOut bool
	var urls []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-o":
			i++
			if i >= len(args) {
				return errors.New("-o needs a value")
			}
			out = args[i]
		case "--json":
			jsonOut = true
		default:
			urls = append(urls, args[i])
		}
	}
	if len(urls) == 0 {
		return errors.New("usage: deadrop get <url> [more-share-urls] [-o file]")
	}

	client := &http.Client{Timeout: 15 * time.Second}
	var payload string
	var meta json.RawMessage
	var bodyKind string
	var shares []string
	var plainFragment string
	var firstID string
	for _, rawURL := range urls {
		id, fragment, base, err := parseDropURL(rawURL)
		if err != nil {
			return err
		}
		if firstID == "" {
			firstID = id
		} else if id != firstID {
			return errors.New("all urls must point at the same drop")
		}
		if strings.HasPrefix(fragment, "s.") {
			shares = append(shares, strings.TrimPrefix(fragment, "s."))
		} else {
			plainFragment = fragment
		}
		req, err := http.NewRequest(http.MethodPost, strings.TrimSuffix(base, "/")+"/api/drops/"+id+"/read", nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("server unreachable: %w", err)
		}
		if resp.StatusCode == http.StatusNotFound {
			_ = resp.Body.Close()
			return errors.New("not found - the secret was already read, expired, or never existed")
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			return fmt.Errorf("server returned %d", resp.StatusCode)
		}
		var body struct {
			Payload string          `json:"payload"`
			Kind    string          `json:"kind"`
			Meta    json.RawMessage `json:"meta"`
		}
		err = json.NewDecoder(resp.Body).Decode(&body)
		_ = resp.Body.Close()
		if err != nil {
			return fmt.Errorf("bad server response: %w", err)
		}
		payload, meta, bodyKind = body.Payload, body.Meta, body.Kind
	}

	var key []byte
	var err error
	if len(shares) > 0 {
		var sm struct {
			Shamir struct {
				Threshold int `json:"threshold"`
			} `json:"shamir"`
		}
		_ = json.Unmarshal(meta, &sm)
		threshold := sm.Shamir.Threshold
		if threshold < 2 {
			threshold = len(shares)
		}
		key, err = crypt.CombineShares(shares, threshold)
	} else {
		key, err = resolveKey(meta, plainFragment)
	}
	if err != nil {
		return err
	}
	env, err := crypt.DecryptPayload(payload, key)
	if err != nil {
		return errors.New("decryption failed - wrong link, corrupted data, or wrong passphrase")
	}

	if env.V == crypt.VersionFiles || bodyKind == "files" {
		dir := out
		if dir == "" {
			dir = "."
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		if jsonOut {
			items := make([]map[string]any, 0, len(env.Files))
			for _, f := range env.Files {
				items = append(items, map[string]any{"name": filepath.Base(f.Name), "size": len(f.Data), "data": crypt.EncodeBytes(f.Data)})
			}
			return printJSON(map[string]any{"kind": "files", "files": items})
		}
		for _, f := range env.Files {
			path := filepath.Join(dir, filepath.Base(f.Name))
			if err := os.WriteFile(path, f.Data, 0o600); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "saved %s (%d bytes)\n", path, len(f.Data))
		}
		return nil
	}
	if bodyKind == "file" || env.Kind == "file" {
		path := out
		if path == "" {
			path = env.Name
			if path == "" {
				path = "secret.bin"
			}
		}
		if jsonOut {
			return printJSON(map[string]any{"kind": "file", "name": filepath.Base(path), "size": len(env.Data), "data": crypt.EncodeBytes(env.Data)})
		}
		if err := os.WriteFile(path, env.Data, 0o600); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "saved %s (%d bytes, link burned)\n", path, len(env.Data))
		return nil
	}
	if jsonOut {
		return printJSON(map[string]any{"kind": "text", "text": string(env.Data)})
	}
	fmt.Print(string(env.Data))
	if len(env.Data) > 0 && env.Data[len(env.Data)-1] != '\n' {
		fmt.Println()
	}
	return nil
}

// parseDropURL extracts id, fragment key and server base from the link.
func parseDropURL(rawURL string) (id, fragment, base string, err error) {
	u := rawURL
	if i := strings.Index(u, "#"); i >= 0 {
		fragment = u[i+1:]
		u = u[:i]
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return "", "", "", errors.New("url must start with http:// or https://")
	}
	path := strings.TrimPrefix(strings.TrimPrefix(u, "http://"), "https://")
	slash := strings.Index(path, "/")
	if slash < 0 {
		return "", "", "", errors.New("url must contain /d/<id>")
	}
	host, rest := path[:slash], path[slash:]
	rest = strings.TrimSuffix(rest, "/")
	if !strings.HasPrefix(rest, "/d/") {
		return "", "", "", errors.New("url must contain /d/<id>")
	}
	id = strings.TrimPrefix(rest, "/d/")
	if id == "" || strings.Contains(id, "/") {
		return "", "", "", errors.New("invalid drop id in url")
	}
	scheme := "http://"
	if strings.HasPrefix(u, "https://") {
		scheme = "https://"
	}
	return id, fragment, scheme + host, nil
}

// resolveKey picks the data key: fragment first, else passphrase unwrap.
func resolveKey(meta json.RawMessage, fragment string) ([]byte, error) {
	if fragment != "" {
		return crypt.DecodeKey(fragment)
	}
	var m struct {
		HasPassphrase bool            `json:"has_passphrase"`
		PBKDF2        *crypt.MetaWrap `json:"pbkdf2"`
	}
	if len(meta) > 0 {
		if err := json.Unmarshal(meta, &m); err != nil {
			return nil, fmt.Errorf("bad meta: %w", err)
		}
	}
	if m.HasPassphrase && m.PBKDF2 != nil {
		pass := os.Getenv("CACHE22_PASSPHRASE")
		if pass == "" {
			entered, err := readSecretLine("Passphrase: ")
			if err != nil {
				return nil, err
			}
			pass = entered
		}
		if pass == "" {
			return nil, errors.New("passphrase required (set CACHE22_PASSPHRASE)")
		}
		return crypt.UnwrapKey(*m.PBKDF2, pass)
	}
	return nil, errors.New("no key in link fragment and drop is not passphrase-protected")
}

func baseName(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}

// runOwnerCommand implements status, revoke and extend with the owner token
// from CACHE22_OWNER_TOKEN.
func runOwnerCommand(cmd string, args []string) error {
	var rawURL string
	for i := 0; i < len(args); i++ {
		if args[i] == "--json" || args[i] == "-o" {
			continue
		}
		if rawURL != "" {
			return fmt.Errorf("unexpected argument %q", args[i])
		}
		rawURL = args[i]
	}
	if rawURL == "" {
		return fmt.Errorf("usage: deadrop %s <url>", cmd)
	}
	id, _, base, err := parseDropURL(rawURL)
	if err != nil {
		return err
	}
	token := os.Getenv("CACHE22_OWNER_TOKEN")
	if token == "" {
		return errors.New("set CACHE22_OWNER_TOKEN")
	}
	method, path := http.MethodGet, "/status"
	switch cmd {
	case "revoke":
		method, path = http.MethodPost, "/revoke"
	case "extend":
		method, path = http.MethodPost, "/extend"
	case "rotate":
		method, path = http.MethodPost, "/rotate"
	}
	var reader io.Reader
	if cmd == "extend" {
		reader = strings.NewReader(`{"ttl":"24h"}`)
	}
	req, err := http.NewRequest(method, strings.TrimSuffix(base, "/")+"/api/drops/"+id+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("server unreachable: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s", strings.TrimSpace(string(body)))
	}
	fmt.Println(strings.TrimSpace(string(body)))
	return nil
}

// runUtility implements config, batch and completion helpers.
// runUtility implements config, batch and completion helpers.
func runUtility(cmd string, args []string) error {
	switch cmd {
	case "config":
		if len(args) > 0 && args[0] == "--json" {
			return printJSON(map[string]string{
				"server":            envOr("CACHE22_SERVER", "http://localhost:8080"),
				"default_ttl":       "1h",
				"default_max_reads": "1",
			})
		}
		fmt.Printf("server=%s\n", envOr("CACHE22_SERVER", "http://localhost:8080"))
		fmt.Printf("default_ttl=1h\ndefault_max_reads=1\n")
		return nil
	case "completion":
		if len(args) == 0 {
			return errors.New("usage: deadrop completion <bash|zsh|fish|powershell>")
		}
		fmt.Print(completionScript(args[0]))
		return nil
	case "batch":
		if len(args) == 0 {
			return errors.New("usage: deadrop batch <jsonl-file>")
		}
		b, err := os.ReadFile(args[0])
		if err != nil {
			return err
		}
		for n, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var rec struct {
				Text       string   `json:"text"`
				Files      []string `json:"files"`
				TTL        string   `json:"ttl"`
				MaxReads   int      `json:"max_reads"`
				Shares     int      `json:"shares"`
				Threshold  int      `json:"threshold"`
				Passphrase string   `json:"passphrase"`
				DryRun     bool     `json:"dry_run"`
			}
			if err := json.Unmarshal([]byte(line), &rec); err != nil {
				return fmt.Errorf("line %d: invalid JSON: %w", n+1, err)
			}
			cfg, err := parseCreateFlags(nil)
			if err != nil {
				return err
			}
			if rec.TTL != "" {
				cfg.ttl = rec.TTL
			}
			if rec.MaxReads > 0 {
				cfg.maxReads = rec.MaxReads
			}
			cfg.shares, cfg.threshold = rec.Shares, rec.Threshold
			if cfg.shares > 0 {
				cfg.maxReads = cfg.shares
			}
			cfg.passphrase = rec.Passphrase
			cfg.dryRun = rec.DryRun
			cfg.jsonOut = true
			if cfg.shares > 0 && (cfg.threshold < 2 || cfg.threshold > cfg.shares || cfg.shares > 10) {
				return fmt.Errorf("line %d: invalid shares/threshold", n+1)
			}
			if rec.Text == "" && len(rec.Files) == 0 {
				return fmt.Errorf("line %d: need text or files", n+1)
			}
			var payload []byte
			var entries []crypt.FileEntry
			kind, name := "text", ""
			for _, path := range rec.Files {
				data, err := os.ReadFile(path)
				if err != nil {
					return fmt.Errorf("line %d: read %s: %w", n+1, path, err)
				}
				entries = append(entries, crypt.FileEntry{Name: baseName(path), Data: data})
			}
			if len(entries) == 0 {
				payload = []byte(rec.Text)
			} else if len(entries) == 1 {
				kind, name, payload = "file", entries[0].Name, entries[0].Data
			} else {
				kind = "files"
			}
			res, err := createDrop(cfg, payload, entries, kind, name)
			if err != nil {
				return fmt.Errorf("line %d: %w", n+1, err)
			}
			if err := printJSON(res); err != nil {
				return err
			}
		}
		return nil
	}
	return fmt.Errorf("unknown utility %q", cmd)
}

func completionScript(shell string) string {
	subcommands := "status revoke extend rotate get batch config completion help"
	flags := "-server -ttl -max-reads -file -passphrase -passphrase-prompt -shares -threshold -dry-run --json -o"
	switch shell {
	case "bash":
		return "# deadrop bash completion\n_deadrop() {\n  local cur=${COMP_WORDS[COMP_CWORD]}\n  if [ $COMP_CWORD -eq 1 ]; then\n    COMPREPLY=( $(compgen -W '" + subcommands + "' -- \"$cur\") )\n  else\n    COMPREPLY=( $(compgen -W '" + flags + "' -- \"$cur\") )\n  fi\n}\ncomplete -F _deadrop deadrop\n"
	case "zsh":
		cmds := strings.Join(strings.Fields(subcommands), "' '")
		fl := strings.Join(strings.Fields(flags), "' '")
		return "#compdef deadrop\n_deadrop() {\n  local -a commands args\n  commands=('" + cmds + "')\n  args=('" + fl + "')\n  if (( CURRENT == 2 )); then _describe 'command' commands; else _describe 'flag' args; fi\n}\ncompdef _deadrop deadrop\n"
	case "fish":
		var b strings.Builder
		b.WriteString("# deadrop fish completion\n")
		for _, c := range strings.Fields(subcommands) {
			fmt.Fprintf(&b, "complete -c deadrop -f -n '__fish_use_subcommand' -a '%s'\n", c)
		}
		for _, f := range strings.Fields(flags) {
			fmt.Fprintf(&b, "complete -c deadrop -f -a '%s'\n", f)
		}
		return b.String()
	case "powershell":
		return "Register-ArgumentCompleter -Native -CommandName deadrop -ScriptBlock {\n  param($wordToComplete)\n  @('" + strings.ReplaceAll(subcommands+" "+flags, " ", "','") + "') | Where-Object { $_ -like \"$wordToComplete*\" } | ForEach-Object { [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_) }\n}\n"
	default:
		return "// unknown shell: " + shell + "\n"
	}
}
