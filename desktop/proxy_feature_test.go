package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestProxyIsolatedCodex(t *testing.T) {
	if os.Getenv("AI_DOCTOR_REAL_CLI_TEST") != "1" {
		t.Skip("opt-in real CLI test")
	}
	cli := codexPath()
	if cli == "" {
		t.Skip("local CLI required")
	}
	home := t.TempDir()
	cfg := filepath.Join(home, "config.toml")
	if err := os.WriteFile(cfg, []byte("# fixture\nmodel = \"test-model\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) ([]byte, error) {
		c := exec.Command(cli, args...)
		c.Env = append(c.Environ(), "CODEX_HOME="+home, "HOME="+home)
		return c.CombinedOutput()
	}
	restarts := 0
	restart := func(context.Context) string { restarts++; return "restart stub" }
	for _, v := range []bool{true, true, false} {
		msg := applyProxy(context.Background(), v, run, restart)
		if !strings.Contains(msg, "已经") && !strings.Contains(msg, "通过 Codex") {
			t.Fatal(msg)
		}
	}
	data, err := os.ReadFile(cfg)
	if err != nil || !strings.Contains(string(data), "test-model") || strings.Contains(string(data), "respect_system_proxy = true") || restarts != 2 {
		t.Fatal("isolated config or restart sequence failed")
	}
}
func TestUnsupportedFlag(t *testing.T) {
	msg := applyProxy(context.Background(), true, func(args ...string) ([]byte, error) {
		if len(args) != 2 {
			t.Fatal("unexpected mutation")
		}
		return []byte("other experimental false"), nil
	}, func(context.Context) string { t.Fatal("unexpected restart"); return "" })
	if !strings.Contains(msg, "未报告支持") {
		t.Fatal(msg)
	}
}
