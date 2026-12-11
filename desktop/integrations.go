package main

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

//go:embed third_party/NOTICES.txt
var acknowledgements string

//go:embed workflow.yml
var workflowTemplate string

type toolEvent struct {
	Cmd, Path, Validation, Codex, Home, Binary, SqliteHome, BackupID, ErrorText string
	Rounds                                                                      int
}

func resources() string {
	if p := os.Getenv("AI_DOCTOR_RESOURCE_DIR"); p != "" {
		return p
	}
	exe, _ := os.Executable()
	base := filepath.Dir(exe)
	if runtime.GOOS == "darwin" {
		return filepath.Join(base, "..", "Resources")
	}
	return filepath.Join(base, "resources")
}
func pythonRuntime(root string) (string, error) {
	if p := os.Getenv("AI_DOCTOR_PYTHON"); p != "" {
		return p, nil
	}
	p := filepath.Join(root, "python", runtime.GOARCH, "bin", "python3")
	if runtime.GOOS == "windows" {
		p = filepath.Join(root, "python", "amd64", "python.exe")
	}
	if _, e := os.Stat(p); e != nil {
		return "", errors.New("随软件附带的运行环境缺失。请完整解压安装包后再打开")
	}
	return p, nil
}

type backupItem struct {
	ID, Label, Kind, Root string
	Restorable            bool
}
type backendResult struct {
	Result  string
	Backups []backupItem
}

func runIntegrated(ctx context.Context, event toolEvent, publish func(string)) string {
	return runBackend(ctx, event, publish).Result
}
func runBackend(ctx context.Context, event toolEvent, publish func(string)) backendResult {
	root := resources()
	python, e := pythonRuntime(root)
	if e != nil {
		return backendResult{Result: e.Error()}
	}
	if event.Cmd == "project-repair" {
		event.Codex = codexPath()
		if event.Codex == "" {
			return backendResult{Result: "请先安装并登录 Codex CLI，再启动项目修复。"}
		}
	}
	data, e := json.Marshal(event)
	if e != nil {
		return backendResult{Result: "工具参数无法读取。"}
	}
	limit, cancel := context.WithTimeout(ctx, 45*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(limit, python, "-I", "-B", filepath.Join(root, "tool_backend.py"))
	cmd.Stdin = strings.NewReader(string(data))
	cmd.Env = append(os.Environ(), "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1")
	configureCancellation(cmd)
	output, e := cmd.StdoutPipe()
	if e != nil {
		return backendResult{Result: "无法读取工具输出。"}
	}
	var diagnostic limitedBuffer
	cmd.Stderr = &diagnostic
	if e = cmd.Start(); e != nil {
		return backendResult{Result: "无法启动随附工具，请检查安装包和系统权限。"}
	}
	cleanup, e := manageChild(cmd)
	if e != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return backendResult{Result: "当前系统无法管理工具子进程，已停止启动。"}
	}
	defer cleanup()
	scanner := bufio.NewScanner(output)
	scanner.Buffer(make([]byte, 4096), 512*1024)
	last := ""
	var backups []backupItem
	progress := ""
	for scanner.Scan() {
		var item struct {
			Progress, Result string
			Backups          []backupItem
		}
		if json.Unmarshal(scanner.Bytes(), &item) != nil {
			continue
		}
		if item.Progress != "" {
			progress = cleanReport(item.Progress)
			publish(progress)
		}
		if item.Backups != nil {
			backups = item.Backups
		}
		if item.Result != "" {
			last = cleanReport(item.Result)
		}
	}
	scanErr := scanner.Err()
	if scanErr != nil {
		// Stop the writer before Wait: a full stdout pipe can otherwise block indefinitely.
		cancel()
	}
	err := cmd.Wait()
	if ctx.Err() != nil {
		return backendResult{Result: "已停止操作。已生成的项目副本与备份保留。\n" + progress}
	}
	if scanErr != nil {
		return backendResult{Result: "工具输出超过可读取的范围。请缩小检查目标后重试。"}
	}
	if limit.Err() != nil {
		return backendResult{Result: "操作达到时间上限，请核对副本或备份后重试。"}
	}
	if last != "" {
		return backendResult{Result: last, Backups: backups}
	}
	if err != nil {
		return backendResult{Result: "工具执行失败。" + cleanReport(diagnostic.String())}
	}
	return backendResult{Result: "工具已结束，请核对检测目标是否存在。"}
}

type limitedBuffer struct{ data []byte }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	b.data = append(b.data, p...)
	if len(b.data) > 24000 {
		b.data = b.data[len(b.data)-24000:]
	}
	return n, nil
}
func (b *limitedBuffer) String() string { return string(b.data) }
func integrationCommand(cmd string) bool {
	switch cmd {
	case "backup-list", "backup-restore", "reconnect-check", "reconnect-fix", "reconnect-http", "reconnect-restore", "db-check", "db-health", "db-preview", "db-fix", "db-backfill", "db-recover", "db-reset", "project-repair":
		return true
	}
	return false
}
func saveWorkflow(path, validation string) error {
	if strings.TrimSpace(validation) == "" || strings.ContainsRune(validation, 0) || strings.Contains(validation, "$"+"{{") {
		return errors.New("请输入正常的验证命令，命令中不能含 GitHub 表达式")
	}
	yaml := strings.ReplaceAll(workflowTemplate, "__VALIDATION__", indentCommand(validation))
	return atomicFile(path, []byte(yaml), 0600)
}
func indentCommand(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i := range lines {
		lines[i] = "          " + lines[i]
	}
	return strings.Join(lines, "\n")
}
func integrationLabel(cmd string) string {
	labels := map[string]string{"backup-list": "备份列表", "backup-restore": "恢复所选备份", "reconnect-check": "重连深入检查", "reconnect-restore": "恢复代理修复备份", "reconnect-fix": "修复代理继承", "reconnect-http": "HTTP 传输对照", "db-check": "启动数据库检查", "db-health": "数据库完整性检查", "db-preview": "数据库修复预览", "db-fix": "数据库修复", "db-backfill": "历史记录索引回填", "db-recover": "数据库恢复", "db-reset": "重建状态数据库", "project-repair": "项目自动修复"}
	return labels[cmd]
}
