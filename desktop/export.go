package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

type reportEntry struct{ Time, Kind, Text string }

func cleanReport(s string) string {
	for _, k := range []string{"OPENAI_API_KEY", "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		if v := os.Getenv(k); len(v) > 3 {
			s = strings.ReplaceAll(s, v, "[已隐藏]")
		}
	}
	if home, e := os.UserHomeDir(); e == nil && len(home) > 1 {
		s = strings.ReplaceAll(s, home, "[用户目录]")
	}
	s = regexp.MustCompile(`sk-[A-Za-z0-9_-]+`).ReplaceAllString(s, "[密钥已隐藏]")
	s = regexp.MustCompile("(?i)(Bearer[ \\t]+)[^\\s]+").ReplaceAllString(s, "$1[已隐藏]")
	s = regexp.MustCompile("(https?://)[^/@\\s]+:[^/@\\s]+@").ReplaceAllString(s, "$1[已隐藏]@")
	return s
}
func exportReport(path string, entries []reportEntry) error {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	// A save dialog asks before replacing an existing file.
	safe := make([]reportEntry, len(entries))
	copy(safe, entries)
	for i := range safe {
		safe[i].Text = cleanReport(safe[i].Text)
	}
	if strings.EqualFold(filepath.Ext(path), ".txt") {
		var text strings.Builder
		fmt.Fprintf(&text, "AI 自检 v0.3.0\n系统 %s　导出时间 %s\n", runtime.GOOS, time.Now().Format(time.RFC3339))
		for _, entry := range safe {
			fmt.Fprintf(&text, "\n—— %s　%s ——\n%s\n", entry.Time, entry.Kind, entry.Text)
		}
		return atomicFile(path, []byte(text.String()), 0600)
	}
	data, err := json.MarshalIndent(struct {
		Version, OS, ExportedAt string
		Entries                 []reportEntry
	}{
		"0.3.0", runtime.GOOS, time.Now().Format(time.RFC3339), safe}, "", "  ")
	if err != nil {
		return err
	}
	return atomicFile(path, data, 0600)
}

func defaultReportPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Downloads", "AI自检报告", "AI自检-"+time.Now().Format("20060102-150405.000000000")+".txt")
}
func revealReport(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if runtime.GOOS == "darwin" {
		return exec.CommandContext(ctx, "/usr/bin/open", "-R", path).Run()
	}
	cmd := exec.CommandContext(ctx, "explorer.exe", "/select,", path)
	hideWindow(cmd)
	return cmd.Run()
}
