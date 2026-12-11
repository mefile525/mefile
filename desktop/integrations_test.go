package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWorkflowGeneration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ci.yml")
	if e := saveWorkflow(path, "python3 -m unittest\nnpm test"); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(path)
	s := string(b)
	for _, required := range []string{"workflow_run:", "head_repository.full_name == github.repository", "openai/codex-action@7c536", "secrets.OPENAI_API_KEY", "Validate repair", "git add --intent-to-add", "python3 -m unittest"} {
		if !strings.Contains(s, required) {
			t.Fatal(required)
		}
	}
	if e := saveWorkflow(path, "$"+"{{ secrets.BAD }}"); e == nil {
		t.Fatal("accepted expression")
	}
}
func TestBundledBackendBridge(t *testing.T) {
	python, e := exec.LookPath("python3")
	if e != nil {
		t.Skip("build-time Python required")
	}
	root, _ := os.Getwd()
	t.Setenv("AI_DOCTOR_RESOURCE_DIR", root)
	t.Setenv("AI_DOCTOR_PYTHON", python)
	home := t.TempDir()
	setup := exec.Command(python, "-c", "import sqlite3,sys;from pathlib import Path;[(lambda c:(c.execute('create table sample(value text)'),c.close()))(sqlite3.connect(Path(sys.argv[1])/n)) for n in ['state_5.sqlite','logs_2.sqlite']]", home)
	if out, e := setup.CombinedOutput(); e != nil {
		t.Fatal(string(out), e)
	}
	result := runIntegrated(context.Background(), toolEvent{Cmd: "db-health", Home: home}, func(string) {})
	if !strings.Contains(result, "执行完成") {
		t.Fatal(result)
	}
}
func TestCancelIntegratedChildren(t *testing.T) {
	if os.Getenv("AI_DOCTOR_WINDOW_TEST") != "1" {
		t.Skip("explicit process-tree test")
	}
	python, e := exec.LookPath("python3")
	if e != nil {
		t.Skip("Python required")
	}
	root, _ := os.Getwd()
	t.Setenv("AI_DOCTOR_RESOURCE_DIR", root)
	t.Setenv("AI_DOCTOR_PYTHON", python)
	project := t.TempDir()
	if out, e := exec.Command("git", "init", "-q", project).CombinedOutput(); e != nil {
		t.Fatal(string(out))
	}
	os.WriteFile(filepath.Join(project, "note.txt"), []byte("fixture"), 0600)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	start := time.Now()
	result := runIntegrated(ctx, toolEvent{Cmd: "project-repair", Path: project, Validation: "python3 -c \"import time;time.sleep(30)\"", Rounds: 1}, func(string) { cancel() })
	if !strings.Contains(result, "已停止") || time.Since(start) > 5*time.Second {
		t.Fatal(result, time.Since(start))
	}
}

func TestBackupListProtocol(t *testing.T) {
	python, e := exec.LookPath("python3")
	if e != nil {
		t.Skip("Python required")
	}
	root, _ := os.Getwd()
	t.Setenv("AI_DOCTOR_RESOURCE_DIR", root)
	t.Setenv("AI_DOCTOR_PYTHON", python)
	home := t.TempDir()
	path := filepath.Join(home, "config.toml")
	os.WriteFile(path, []byte("fixture"), 0600)
	b, e := backupConfig(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = finishBackup(path, b); e != nil {
		t.Fatal(e)
	}
	result := runBackend(context.Background(), toolEvent{Cmd: "backup-list", Home: home}, func(string) {})
	if len(result.Backups) != 1 || !result.Backups[0].Restorable || !strings.HasPrefix(result.Backups[0].ID, "go:") {
		t.Fatal(result)
	}
	after, _ := os.ReadFile(path)
	if string(after) != "fixture" {
		t.Fatal("list modified config")
	}
}

func TestOversizedBackendOutputReturnsPromptly(t *testing.T) {
	python, e := exec.LookPath("python3")
	if e != nil {
		t.Skip("Python required")
	}
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "tool_backend.py"), []byte("import sys,time\nsys.stdout.write('{\"result\":\"'+ 'x'*4000000 + '\"}\\n');sys.stdout.flush();time.sleep(30)\n"), 0600)
	t.Setenv("AI_DOCTOR_RESOURCE_DIR", root)
	t.Setenv("AI_DOCTOR_PYTHON", python)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	start := time.Now()
	text := runIntegrated(ctx, toolEvent{Cmd: "backup-list"}, func(string) {})
	if !strings.Contains(text, "超过") || time.Since(start) > 2*time.Second {
		t.Fatal(text, time.Since(start))
	}
}
