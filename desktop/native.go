package main

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"
)

//go:embed window.js
var macWindow string

//go:embed window.ps1
var winWindow string

//go:embed sample.ps1
var winSample string

func ps(script string) *exec.Cmd {
	chars := utf16.Encode([]rune(script))
	b := make([]byte, len(chars)*2)
	for i, v := range chars {
		binary.LittleEndian.PutUint16(b[i*2:], v)
	}
	return exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-EncodedCommand", base64.StdEncoding.EncodeToString(b))
}

func networkReading(ctx context.Context, ip bool) reading {
	url := apiBase + "/models"
	if ip {
		url = "https://api.ipify.org"
	}
	deadline, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	var c *exec.Cmd
	if runtime.GOOS == "darwin" {
		args := []string{"--ignore-location", "-H", "Cache-Control: no-cache"}
		if ip {
			args = append(args, "-o", "-")
		} else {
			args = append(args, "-D", "-", "-o", "/dev/null")
		}
		c = exec.CommandContext(deadline, "/usr/bin/nscurl", append(args, url)...)
	} else {
		p := ps(winSample)
		c = exec.CommandContext(deadline, p.Path, p.Args[1:]...)
		c.Env = append(c.Environ(), "AI_DOCTOR_TARGET="+url)
		hideWindow(c)
	}
	out, err := c.Output()
	v := strings.TrimSpace(string(out))
	if err != nil {
		return reading{"", deadline.Err() == context.DeadlineExceeded}
	}
	if runtime.GOOS == "darwin" && !ip {
		fields := strings.Fields(v)
		if len(fields) >= 2 && strings.HasPrefix(fields[0], "HTTP/") {
			v = fields[1]
		} else {
			v = ""
		}
	}
	return reading{v, v == "timeout"}
}

type view struct {
	Text       string
	Busy       bool
	Action     string
	Follow     bool
	Line       bool
	Completed  int
	ReportPath string
	Backups    []backupItem
	BackupHome string
}

func native() error {
	dir, e := os.MkdirTemp("", "ai-doctor-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "view.json")
	lastReport := ""
	write := func(v view) {
		v.ReportPath = lastReport
		b, _ := json.Marshal(v)
		tmp := path + ".new"
		if os.WriteFile(tmp, b, 0600) == nil {
			for attempt := 0; attempt < 5; attempt++ {
				if os.Rename(tmp, path) == nil {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
		}
	}
	creditsPath := filepath.Join(dir, "credits.txt")
	if e = os.WriteFile(creditsPath, []byte(acknowledgements), 0600); e != nil {
		return e
	}
	write(view{Text: "选择 Codex 或 API 检查配置。线路检测连续约 3 分钟，每 15 秒查询 ipify 的 IPv4 出口和 OpenAI 官方 API。只显示出口是否变化。"})
	var ui *exec.Cmd
	if runtime.GOOS == "darwin" {
		ui = exec.Command("/usr/bin/osascript", "-l", "JavaScript", "-e", macWindow, path, creditsPath)
	} else {
		ui = ps(winWindow)
		ui.Env = append(ui.Environ(), "AI_DOCTOR_VIEW="+path, "AI_DOCTOR_CREDITS="+creditsPath)
		hideWindow(ui)
	}
	ui.Stderr = os.Stderr
	pipe, e := ui.StdoutPipe()
	if e != nil {
		return e
	}
	if e = ui.Start(); e != nil {
		return e
	}
	cmds := make(chan string)
	exit := make(chan struct{})
	defer close(exit)
	go func() {
		defer close(cmds)
		sc := bufio.NewScanner(pipe)
		for sc.Scan() {
			select {
			case cmds <- strings.TrimSpace(sc.Text()):
			case <-exit:
				return
			}
		}
	}()
	d := doctor{readBase: storedBase, writeBase: saveBase}
	var history []reportEntry
	var cancel context.CancelFunc
	done := make(chan view, 1)
	var allowed string
	mode := "codex"
	operation := "自检"
	for {
		select {
		case v := <-done:
			history = append(history, reportEntry{time.Now().Format(time.RFC3339), operation, v.Text})
			cancel()
			cancel = nil
			allowed = v.Action
			write(v)
		case command, ok := <-cmds:
			if !ok {
				if cancel != nil {
					cancel()
					<-done
				}
				return ui.Wait()
			}
			event := toolEvent{}
			if strings.HasPrefix(command, "{") {
				if json.Unmarshal([]byte(command), &event) != nil {
					continue
				}
				if event.Cmd == "export" && cancel == nil {
					destination := event.Path
					if destination == "" {
						destination = defaultReportPath()
					}
					text := "报告已保存到 " + destination
					if runtime.GOOS == "darwin" {
						text += "。可点击「显示报告」在访达中找到文件。"
					}
					if len(history) == 0 {
						text = "请先完成一次检测，再导出报告。"
					} else if exportReport(destination, history) != nil {
						text = "报告保存失败。请检查下载文件夹的权限和可用空间后重试。"
					} else {
						lastReport = destination
					}
					write(view{Text: text})
				}
				if event.Cmd == "ci-generate" && cancel == nil {
					text := "CI 工作流已保存。请放入目标项目 .github/workflows/，核对 CI 名称和 main 分支，配置 GitHub Secret OPENAI_API_KEY 后启用。"
					if e := saveWorkflow(event.Path, event.Validation); e != nil {
						text = "工作流未保存：" + e.Error()
					}
					write(view{Text: text})
					continue
				}
				if event.Cmd == "export" {
					continue
				}
				command = event.Cmd
				if command == "explain-error" && cancel == nil {
					text := event.ErrorText
					if len(text) > 16384 {
						text = text[:16384]
					}
					result := explainError(text)
					history = append(history, reportEntry{time.Now().Format(time.RFC3339), "报错解读", result})
					write(view{Text: result})
					continue
				}
			}
			if command == "reveal-report" && cancel == nil && lastReport != "" {
				if e := revealReport(lastReport); e != nil {
					write(view{Text: "打开文件位置失败。报告保存在 " + lastReport})
				} else {
					write(view{Text: "已打开报告所在文件夹。\n报告文件 " + lastReport})
				}
				continue
			}
			if command == "stop" {
				if cancel != nil {
					cancel()
				}
				continue
			}
			if cancel != nil {
				continue
			}
			if command == "restore" {
				command = "backup-list"
				event.Cmd = command
			}
			proxyChange := command == "proxy-on" || command == "proxy-off"
			integrated := integrationCommand(command)
			if !integrated && !proxyChange && command != "codex" && command != "api" && command != "line-codex" && command != "line-api" && (command == "" || command != allowed) {
				continue
			}
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.Background())
			if command == "codex" || command == "api" {
				mode = command
			}
			operation = map[string]string{"codex": "Codex 自检", "api": "API 自检", "line-codex": "Codex 线路检测", "line-api": "API 线路检测", "restore": "配置恢复", "proxy-on": "启用系统代理", "proxy-off": "关闭系统代理"}[command]
			if operation == "" {
				operation = integrationLabel(command)
				if operation == "" {
					operation = "配置操作"
				}
			}
			selected := mode
			allowed = ""
			lineRun := strings.HasPrefix(command, "line-")
			write(view{Text: "正在检测，请稍候…", Busy: true, Line: lineRun})
			go func() {
				v := view{}
				if integrated {
					event.Cmd = command
					result := runBackend(ctx, event, func(text string) { write(view{Text: text, Busy: true, Line: true}) })
					v.Text = result.Result
					v.Backups = result.Backups
					v.BackupHome = event.Home
					done <- v
					return
				}
				if proxyChange {
					v.Text = postOperation(ctx, changeProxy(ctx, command == "proxy-on"), func(c context.Context) []finding { return d.scan(c, "codex") })
					done <- v
					return
				}
				if lineRun {
					v.Line = true
					var last string
					stability(ctx, &d, strings.TrimPrefix(command, "line-"), func(s string) {
						last = s
						v.Completed++
						write(view{Text: s, Busy: true, Line: true, Completed: v.Completed})
					})
					v.Text = last
					if ctx.Err() != nil {
						v.Text = "已停止；以下是已完成的采样。\n" + last
					}
					done <- v
					return
				}
				if command != selected {
					msg, err := d.fix(ctx, command)
					if err != nil {
						msg = err.Error()
					}
					v.Text = msg + "\n\n"
				}
				rows := d.scan(ctx, selected)
				if command != selected {
					v.Text += retestSummary(rows) + "\n\n"
				}
				if ctx.Err() != nil {
					v.Text = "已停止；检测或复测未完成，不能确认可用。"
					done <- v
					return
				}
				issues := 0
				for _, r := range rows {
					if r.State == "需处理" {
						issues++
					}
				}
				if issues == 0 {
					v.Text += "本次可检查的项目未发现明显异常；鉴权、模型生成和流式稳定性未验证。如果仍用不了，请解读实际报错或检测线路。\n\n"
				} else {
					v.Text += fmt.Sprintf("发现 %d 项需要核对，请按下面的建议处理后重新检测。\n\n", issues)
				}
				for _, r := range rows {
					v.Text += fmt.Sprintf("【%s】%s\n%s\n\n", r.State, r.Title, r.Detail)
					if r.Action != "" {
						v.Action = r.Action
					}
				}
				v.Follow = true
				done <- v
			}()
		}
	}
}
