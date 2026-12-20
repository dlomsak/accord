package bd

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/dlomsak/accord/internal/schema"
)

// Client wraps the `bd` CLI exclusively — no direct Dolt or SQLite access.
type Client struct {
	WorkspaceDir string
	BinPath      string
}

// NewClient locates `bd` on PATH or ~/.local/bin and binds to workspaceDir.
func NewClient(workspaceDir string) (*Client, error) {
	abs, err := filepath.Abs(workspaceDir)
	if err != nil {
		return nil, err
	}
	bin := resolveBinary("bd")
	return &Client{
		WorkspaceDir: abs,
		BinPath:      bin,
	}, nil
}

func resolveBinary(name string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidate := filepath.Join(home, ".local", "bin", name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return name
}

// Run executes `bd` with non-interactive environment settings.
func (c *Client) Run(noHooks bool, stdin string, args ...string) (string, string, error) {
	cmd := exec.Command(c.BinPath, args...)
	cmd.Dir = c.WorkspaceDir

	env := os.Environ()
	if home, err := os.UserHomeDir(); err == nil {
		localBin := filepath.Join(home, ".local", "bin")
		env = ensurePathContains(env, localBin)
	}
	env = append(env, "BD_NON_INTERACTIVE=1")
	if noHooks {
		env = append(env, "BD_NO_HOOKS=1")
	}
	cmd.Env = env

	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			msg = err.Error()
		}
		return stdout.String(), stderr.String(), fmt.Errorf("bd %s failed: %s", strings.Join(args, " "), msg)
	}
	return stdout.String(), stderr.String(), nil
}

func ensurePathContains(env []string, dir string) []string {
	for i, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			val := strings.TrimPrefix(kv, "PATH=")
			if !strings.Contains(val, dir) {
				env[i] = "PATH=" + dir + string(os.PathListSeparator) + val
			}
			return env
		}
	}
	return append(env, "PATH="+dir)
}

// IsInitialized checks for a `.beads/` directory in WorkspaceDir.
func (c *Client) IsInitialized() bool {
	info, err := os.Stat(filepath.Join(c.WorkspaceDir, ".beads"))
	return err == nil && info.IsDir()
}

// Version returns the installed `bd` version string.
func (c *Client) Version() (string, error) {
	out, _, err := c.Run(true, "", "version")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// Init runs `bd init --non-interactive` if `.beads/` is missing.
func (c *Client) Init(prefix string) error {
	if c.IsInitialized() {
		return nil
	}
	args := []string{"init", "--non-interactive", "--skip-hooks", "--skip-agents", "--role", "maintainer"}
	if prefix != "" {
		args = append(args, "--prefix", prefix)
	}
	_, _, err := c.Run(true, "", args...)
	return err
}

// ConfigSet executes `bd config set <key> <value>`.
func (c *Client) ConfigSet(key, value string) error {
	_, _, err := c.Run(true, "", "config", "set", key, value)
	return err
}

// ConfigGet executes `bd config get <key>` and returns trimmed output ("" if unset).
func (c *Client) ConfigGet(key string) string {
	out, _, err := c.Run(true, "", "config", "get", key)
	if err != nil {
		return ""
	}
	val := strings.TrimSpace(out)
	if strings.Contains(val, "not found") || strings.Contains(val, "not set") {
		return ""
	}
	return val
}

// Remember stores a persistent memory key injected by `bd prime`.
func (c *Client) Remember(key, content string) error {
	_, _, err := c.Run(true, "", "remember", content, "--key", key)
	return err
}

// Export streams all issues via `bd export` (JSONL) into typed BeadRecords.
func (c *Client) Export() ([]schema.BeadRecord, error) {
	if !c.IsInitialized() {
		return nil, fmt.Errorf("no .beads/ directory found in %s (run `bd init` or `accord init --init-beads`)", c.WorkspaceDir)
	}
	out, _, err := c.Run(true, "", "export", "--all")
	if err != nil {
		// Fall back to plain `bd export` on older versions if --all differs
		out, _, err = c.Run(true, "", "export")
		if err != nil {
			return nil, err
		}
	}

	var beads []schema.BeadRecord
	scanner := bufio.NewScanner(strings.NewReader(out))
	// Allow large metadata payloads (up to 4MB per line)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 4*1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}
		var rec schema.BeadRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			continue
		}
		if rec.RecordType != "" && rec.RecordType != "issue" {
			continue
		}
		if rec.ID == "" {
			continue
		}
		beads = append(beads, rec)
	}
	return beads, scanner.Err()
}

// UpdateMetadata merges or replaces the full metadata JSON on a bead (with BD_NO_HOOKS=1).
func (c *Client) UpdateMetadata(beadID string, metadata map[string]interface{}) error {
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	_, _, err = c.Run(true, "", "update", beadID, "--metadata", string(encoded))
	return err
}

// SetState calls `bd set-state <id> <dim>=<val> --reason <reason>` (with BD_NO_HOOKS=1).
func (c *Client) SetState(beadID, dimension, value, reason string) error {
	args := []string{"set-state", beadID, fmt.Sprintf("%s=%s", dimension, value)}
	if reason != "" {
		args = append(args, "--reason", reason)
	}
	_, _, err := c.Run(true, "", args...)
	return err
}

// GateResolve closes a gate bead via `bd gate resolve <gateID> --reason <reason>`.
func (c *Client) GateResolve(gateID, reason string) error {
	args := []string{"gate", "resolve", gateID}
	if reason != "" {
		args = append(args, "--reason", reason)
	}
	_, _, err := c.Run(true, "", args...)
	if err != nil {
		// Fallback to `bd close` if gate resolve flag differs across versions
		closeArgs := []string{"close", gateID}
		if reason != "" {
			closeArgs = append(closeArgs, "--reason", reason)
		}
		_, _, err2 := c.Run(true, "", closeArgs...)
		if err2 != nil {
			return err
		}
	}
	return nil
}

// Close closes a bead with a reason (with BD_NO_HOOKS=1).
func (c *Client) Close(beadID, reason string) error {
	args := []string{"close", beadID}
	if reason != "" {
		args = append(args, "--reason", reason)
	}
	_, _, err := c.Run(true, "", args...)
	return err
}

// Ready returns open unblocked beads from `bd ready --json`.
func (c *Client) Ready() ([]schema.ReadyBeadSummary, error) {
	out, _, err := c.Run(true, "", "ready", "--json")
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(out)
	if trimmed == "" || trimmed == "null" {
		return []schema.ReadyBeadSummary{}, nil
	}
	var rows []schema.ReadyBeadSummary
	if err := json.Unmarshal([]byte(trimmed), &rows); err != nil {
		return nil, fmt.Errorf("failed to parse `bd ready --json`: %w", err)
	}
	return rows, nil
}
