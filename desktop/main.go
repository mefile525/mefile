package main

import (
	"context"
	"crypto/x509"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const apiBase = "https://api.openai.com/v1"

type finding struct{ Title, State, Detail, Action string }

func wrongBase(v string) bool { return v != "" && strings.TrimRight(v, "/") != apiBase }

func probe(ctx context.Context, url string, chat bool) finding {
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return probeWithClient(ctx, url, chat, client)
}
func transportFinding(err error) finding {
	row := finding{"官方端点连通性", "需处理", "", ""}
	var dns *net.DNSError
	var cert *x509.UnknownAuthorityError
	var netErr net.Error
	switch {
	case errors.As(err, &dns):
		row.Detail = "域名解析失败。检查当前网络的 DNS 和代理域名，再重新检测。"
	case errors.As(err, &cert):
		row.Detail = "证书链不受信任。检查系统时间、可信根证书及公司代理。"
	case errors.As(err, &netErr) && netErr.Timeout():
		row.Detail = "连接超时。检查网络、代理端口和防火墙。"
	default:
		row.Detail = "连接或 TLS 握手失败。核对网络、代理和证书配置。"
	}
	return row
}

func codexPath() string {
	names := []string{"codex"}
	if runtime.GOOS == "darwin" {
		names = append(names, "/Applications/Codex.app/Contents/Resources/codex", "/Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex", "/opt/homebrew/bin/codex", "/usr/local/bin/codex")
	}
	for _, name := range names {
		if p, e := exec.LookPath(name); e == nil {
			return p
		}
	}
	return ""
}
func codexCmd(ctx context.Context, path string, args ...string) *exec.Cmd {
	// npm's Windows launcher is a command script. Resolve the native binary instead of interpreting shell text.
	return platformCodex(ctx, path, args...)
}

func storedBase(ctx context.Context) (string, error) {
	var c *exec.Cmd
	if runtime.GOOS == "windows" {
		c = exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "[Console]::Write([Environment]::GetEnvironmentVariable('OPENAI_BASE_URL','User'))")
	} else {
		c = exec.CommandContext(ctx, "/bin/launchctl", "getenv", "OPENAI_BASE_URL")
	}
	b, e := c.Output()
	return strings.TrimRight(string(b), "\r\n"), e
}
func saveBase(ctx context.Context, value string) error {
	var c *exec.Cmd
	if runtime.GOOS == "windows" {
		c = exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; [Environment]::SetEnvironmentVariable('OPENAI_BASE_URL',$env:AI_DOCTOR_RESTORE_VALUE,'User')")
		c.Env = append(os.Environ(), "AI_DOCTOR_RESTORE_VALUE="+value)
	} else {
		c = exec.CommandContext(ctx, "/bin/launchctl", "setenv", "OPENAI_BASE_URL", value)
	}
	return c.Run()
}

type doctor struct {
	readBase     func(context.Context) (string, error)
	writeBase    func(context.Context, string) error
	previous     string
	loginAllowed bool
}

func (d *doctor) scan(ctx context.Context, mode string) []finding { return d.inspect(ctx, mode, true) }
func (d *doctor) inspect(ctx context.Context, mode string, online bool) []finding {
	var rows []finding
	if mode == "api" {
		base := os.Getenv("OPENAI_BASE_URL")
		key := os.Getenv("OPENAI_API_KEY")
		if key == "" {
			rows = append(rows, finding{"API 密钥", "信息", "这里没有读到 API 密钥。如果你用 ChatGPT 账号登录 Codex，请选择 Codex 自检；检测线路也不需要密钥。只有自己的 API 程序需要密钥时，再核对该程序的设置。", ""})
		} else if strings.IndexFunc(key, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
			rows = append(rows, finding{"API 密钥", "需处理", "密钥含空白或非 ASCII 字符。检查故障程序的配置来源。", ""})
		} else {
			rows = append(rows, finding{"API 密钥", "信息", "当前进程可见密钥。检测不会发送或显示密钥。", ""})
		}
		if wrongBase(base) {
			row := finding{"API 服务地址", "需处理", "当前进程配置了非默认地址。若本来就使用自建网关，请保留；若要直连，请在原设置处改为 " + apiBase + "，然后重启应用。", ""}
			if stored, e := d.readBase(ctx); e == nil && base == stored {
				row.Action = "base"
			}
			return append(rows, row)
		}
		row := finding{"API 服务地址", "通过", "使用 OpenAI 官方地址。", ""}
		if d.previous != "" {
			row.Action = "undo"
		}
		rows = append(rows, row)
	} else {
		d.loginAllowed = false
		path := codexPath()
		if path == "" {
			return []finding{{"Codex CLI", "需处理", "当前启动环境找不到 codex。请检查 CLI 安装与 PATH，再重新打开工具。", ""}}
		}
		rows = append(rows, finding{"Codex CLI", "通过", "已找到本机的 Codex 命令。", ""})
		featureCtx, cancelFeature := context.WithTimeout(ctx, 5*time.Second)
		output, featureErr := codexCmd(featureCtx, path, "features", "list").CombinedOutput()
		cancelFeature()
		if on, ok := flagValue(output); ok && featureErr == nil {
			state := "关闭"
			if on {
				state = "启用"
			}
			rows = append(rows, finding{"Codex 系统代理", "信息", "当前 respect_system_proxy 为" + state + "。用户配置位置：" + configFile() + "。需要修改时，点击 Codex 系统代理；软件会先备份。", ""})
		}
		statusCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		b, err := codexCmd(statusCtx, path, "login", "status").CombinedOutput()
		status := strings.ToLower(string(b))
		if strings.Contains(status, "not logged in") {
			d.loginAllowed = true
			return append(rows, finding{"Codex 登录", "需处理", "CLI 报告尚未登录。可以启动官方登录流程，完成后重新检测。", "login"})
		}
		if err != nil || !strings.Contains(status, "logged in") {
			return append(rows, finding{"Codex 登录", "需处理", "登录状态无法确认。请在原应用中检查登录方式及 CLI 是否可启动。", ""})
		}
		chat := strings.Contains(status, "chatgpt")
		if !chat && !strings.Contains(status, "api key") {
			return append(rows, finding{"Codex 登录", "需处理", "未识别当前 CLI 的认证方式。请在原应用检查登录状态。", ""})
		}
		label := "API Key"
		if chat {
			label = "ChatGPT"
		}
		rows = append(rows, finding{"Codex 登录", "通过", "CLI 报告已使用 " + label + " 登录。", ""})
		if chat && online {
			return append(rows, probe(ctx, "https://chatgpt.com/backend-api/codex/responses", true))
		}
	}
	if !online {
		return rows
	}
	return append(rows, probe(ctx, apiBase+"/models", false))
}
func (d *doctor) fix(ctx context.Context, action string) (string, error) {
	switch action {
	case "base", "undo":
		current, e := d.readBase(ctx)
		if e != nil || current != os.Getenv("OPENAI_BASE_URL") {
			return "", errors.New("配置来源已变化，请重新启动工具后检测。")
		}
		value := apiBase
		if action == "undo" {
			if d.previous == "" || current != apiBase {
				return "", errors.New("当前没有可撤销的修改。")
			}
			value = d.previous
		} else if !wrongBase(current) {
			return "", errors.New("当前配置无需修复。")
		}
		if e = d.writeBase(ctx, value); e != nil {
			return "", errors.New("写入当前用户配置失败，请在原设置处修改。")
		}
		if action == "base" {
			d.previous = current
		} else {
			d.previous = ""
		}
		os.Setenv("OPENAI_BASE_URL", value)
		return "已更新服务地址。请重新启动故障应用后复测。", nil
	case "login":
		p := codexPath()
		if !d.loginAllowed || p == "" {
			return "", errors.New("请先检测 Codex 登录状态。")
		}
		d.loginAllowed = false
		loginCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		defer cancel()
		if codexCmd(loginCtx, p, "login").Run() != nil {
			return "", errors.New("登录未完成。请在 Codex 中登录后重新检测。")
		}
		return "登录流程已结束。", nil
	}
	return "", errors.New("未知操作。")
}
func main() {
	if err := native(); err != nil {
		log.Print(err)
	}
}
