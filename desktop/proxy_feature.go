package main

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const proxyFlag = "respect_system_proxy"

func flagValue(output []byte) (bool, bool) {
	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == proxyFlag {
			last := fields[len(fields)-1]
			return last == "true", last == "true" || last == "false"
		}
	}
	return false, false
}

func applyProxy(ctx context.Context, enabled bool, run func(...string) ([]byte, error), restart func(context.Context) string) string {
	current := func() (bool, bool) {
		out, err := run("features", "list")
		if err != nil {
			return false, false
		}
		return flagValue(out)
	}
	old, ok := current()
	if !ok {
		return "当前 Codex CLI 未报告支持 respect_system_proxy。请确认安装版本及 PATH。"
	}
	verb, label := "disable", "关闭"
	if enabled {
		verb, label = "enable", "启用"
	}
	if old == enabled {
		return "respect_system_proxy 已经" + label + "，无需修改。"
	}
	if _, err := run("features", verb, proxyFlag); err != nil {
		return "Codex 未能保存该开关。请检查 CODEX_HOME、配置格式和写入权限。"
	}
	after, ok := current()
	if !ok || after != enabled {
		return "已尝试保存，但无法验证生效值。请核对用户配置或管理策略；已跳过重启。"
	}
	return "已备份配置，并通过 Codex 验证 respect_system_proxy 已" + label + "。\n" + restart(ctx)
}

func changeProxy(ctx context.Context, enabled bool) string {
	path := codexPath()
	if path == "" {
		return "找不到 Codex CLI，请检查安装或 PATH。"
	}
	return applyProxy(ctx, enabled, backedCodex(ctx, path, configFile()), restartDesktop)
}
func backedCodex(ctx context.Context, path, config string) func(...string) ([]byte, error) {
	return func(args ...string) ([]byte, error) {
		c, cancel := context.WithTimeout(ctx, 12*time.Second)
		defer cancel()
		if len(args) > 1 && args[0] == "features" && args[1] != "list" {
			before, _, existed, err := configBytes(config)
			if err != nil {
				return nil, err
			}
			backup, err := backupConfig(config)
			if err != nil {
				return nil, err
			}
			if !sameConfig(config, before, existed) {
				return nil, fmt.Errorf("配置在备份时发生变化")
			}
			out, runErr := platformCodex(c, path, args...).CombinedOutput()
			if err = finishBackup(config, backup); err != nil {
				return nil, err
			}
			return out, runErr
		}
		return platformCodex(c, path, args...).CombinedOutput()
	}
}

func restartDesktop(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		const script = `ObjC.import('AppKit');
function run(){
 const apps=$.NSRunningApplication.runningApplicationsWithBundleIdentifier('com.openai.codex');
 if(Number(apps.count)===0)return 'inactive';
 if(Number(apps.count)!==1)return 'ambiguous';
 const a=apps.objectAtIndex(0), url=a.bundleURL;
 if(!a.terminate)return 'pending';
 const until=Date.now()+15000;
 while(!a.terminated && Date.now()<until) $.NSRunLoop.currentRunLoop.runUntilDate($.NSDate.dateWithTimeIntervalSinceNow(0.2));
 if(!a.terminated)return 'pending';
 return $.NSWorkspace.sharedWorkspace.openURL(url) ? 'started':'failed';
}`
		cmd = exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", script)
	} else {
		script := `$ErrorActionPreference='Stop'
$p=@(Get-Process -Name Codex -ErrorAction SilentlyContinue | Where-Object {$_.MainWindowHandle -ne 0 -and $_.MainModule.FileVersionInfo.CompanyName -match 'OpenAI'})
if($p.Count -eq 0){'inactive';return}
if($p.Count -ne 1){'ambiguous';return}
$app=$p[0];$path=$app.MainModule.FileName
if(!$app.CloseMainWindow() -or !$app.WaitForExit(15000)){'pending';return}
Start-Process -FilePath $path -ErrorAction Stop
'started'`
		p := ps(script)
		cmd = exec.CommandContext(ctx, p.Path, p.Args[1:]...)
		hideWindow(cmd)
	}
	out, err := cmd.Output()
	if err == nil {
		switch strings.TrimSpace(string(out)) {
		case "started":
			return "已正常退出并重新启动 Codex 桌面应用。"
		case "inactive":
			return "未发现可识别的运行中 Codex 桌面窗口。下次启动时加载配置；终端或 IDE 中的 Codex 请手动重启。"
		case "pending":
			return "Codex 尚未正常退出。请保存工作并手动重启。"
		}
	}
	return "配置已保存，自动重启未确认。请手动退出并重新打开 Codex。"
}
