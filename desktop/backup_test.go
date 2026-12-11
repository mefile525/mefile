package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupRestore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	original := []byte("# keep comment\n[features]\nrespect_system_proxy = false\n")
	os.WriteFile(path, original, 0600)
	b, e := backupConfig(path)
	if e != nil {
		t.Fatal(e)
	}
	os.WriteFile(path, []byte("changed"), 0600)
	if e = finishBackup(path, b); e != nil {
		t.Fatal(e)
	}
	os.WriteFile(path, []byte("external change"), 0600)
	if restoreConfig(path) == nil {
		t.Fatal("overwrote external edit")
	}
	os.WriteFile(path, []byte("changed"), 0600)
	if e = restoreConfig(path); e != nil {
		t.Fatal(e)
	}
	data, _ := os.ReadFile(path)
	if string(data) != string(original) {
		t.Fatal("restore mismatch")
	}
	if restoreConfig(path) == nil {
		t.Fatal("consumed backup reused")
	}
}
func TestRestoreMissingOriginal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	b, e := backupConfig(path)
	if e != nil {
		t.Fatal(e)
	}
	os.WriteFile(path, []byte("created"), 0600)
	finishBackup(path, b)
	if e = restoreConfig(path); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("originally missing file retained")
	}
}
func TestExportPrivacy(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-secret-key")
	path := filepath.Join(t.TempDir(), "report.json")
	e := exportReport(path, []reportEntry{{Text: "key test-secret-key sk-another-secret"}})
	if e != nil {
		t.Fatal(e)
	}
	data, _ := os.ReadFile(path)
	if !json.Valid(data) || strings.Contains(string(data), "test-secret-key") || strings.Contains(string(data), "sk-another-secret") {
		t.Fatal("unsafe export")
	}
}

func TestRealCLIBackupAndRestore(t *testing.T) {
	if os.Getenv("AI_DOCTOR_REAL_CLI_TEST") != "1" {
		t.Skip("opt-in real CLI test; normal suite uses fixtures")
	}
	cli := codexPath()
	if cli == "" {
		t.Skip("CLI required")
	}
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	path := filepath.Join(home, "config.toml")
	original := []byte("# preserve me\nmodel = \"test-model\"\n")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	restarted := false
	msg := applyProxy(context.Background(), true, backedCodex(context.Background(), cli, path), func(context.Context) string { restarted = true; return "test restart" })
	if !strings.Contains(msg, "已备份") || !restarted {
		t.Fatal(msg)
	}
	if err := restoreConfig(path); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if string(data) != string(original) {
		t.Fatal("original bytes not restored")
	}
}

func TestTextReport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "报告.txt")
	t.Setenv("OPENAI_API_KEY", "never-export-this")
	if e := exportReport(path, []reportEntry{{Kind: "API 自检", Text: "网络可达 never-export-this"}}); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(path)
	if e != nil || !strings.Contains(string(b), "网络可达") || strings.Contains(string(b), "never-export-this") {
		t.Fatal("text export failed")
	}
}
