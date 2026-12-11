package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// A response proves reachability only. No credential or billable request is sent.
func classifyHTTP(status int, body []byte, anonymous bool) finding {
	var payload struct {
		Error struct{ Code, Type, Message string }
	}
	_ = json.Unmarshal(body, &payload)
	code := strings.ToLower(payload.Error.Code)
	evidence := strings.ToLower(code + " " + payload.Error.Type + " " + payload.Error.Message)
	row := finding{"服务响应", "需处理", fmt.Sprintf("HTTP %d。", status), ""}
	switch {
	case anonymous && status == 401:
		row.State = "通过"
		row.Detail += "匿名请求已到达端点；未验证密钥、账号权限、额度或模型生成与流式连接。实际请求报 401 时需另查鉴权。"
	case strings.Contains(evidence, "ip not authorized") || strings.Contains(evidence, "ip_not_authorized"):
		row.Detail += "错误指向项目或组织的 IP 白名单；核对允许的出口地址与管理员设置，不能直接认定出口被污染。"
	case code == "invalid_api_key":
		row.Detail += "鉴权未通过。检查故障程序实际使用的密钥、登录状态及项目/组织设置；不要把密钥发给他人。"
	case code == "credit_balance_exhausted":
		row.Detail += "API 预付余额已耗尽。由账号所有者核对 API 账单；反复重连无法恢复余额。"
	case strings.Contains(code, "spend_limit"):
		row.Detail += "已达到账号、项目或密钥的支出上限。核对对应支出设置，反复重试无效。"
	case code == "insufficient_quota" || strings.Contains(code, "usage_limit") || strings.Contains(evidence, "current quota"):
		row.Detail += "API 额度不足或达到使用上限。核对 API 余额、额度与限制；ChatGPT 订阅与 API 计费分开。"
	case code == "rate_limit_exceeded" || code == "slow_down" || strings.Contains(evidence, "rate_limit_error"):
		row.Detail += "触发请求或 token 限流。降低并发和请求频率，按 Retry-After 或退避重试。"
	case code == "server_is_overloaded" || strings.Contains(evidence, "at capacity") || strings.Contains(evidence, "overloaded"):
		row.Detail += "服务端或所选模型当前容量不足。稍后重试并核对服务状态；此证据不支持修改电脑网络配置。"
	case status == 401:
		row.Detail += "鉴权未通过。核对故障程序实际使用的密钥、登录状态、项目和组织设置。"
	case status == 429:
		row.Detail += "仅凭 429 不能区分额度不足与限流。请在「解读报错」粘贴不含密钥的 error.code/type 或完整错误正文。"
	case status == 403:
		row.Detail += "访问被拒。需结合错误正文核对地区、项目权限或访问策略；无法据此认定 IP 污染或账号被封。"
	case code == "model_not_found" || status == 404:
		row.Detail += "核对模型名称、账号项目的访问权限与请求地址。404 本身不能确认账号被封。"
	case status >= 500:
		row.Detail += "服务端或中间代理暂时异常。核对官方状态，稍后重试，并保留请求 ID；不能据此确定是本机配置问题。"
	default:
		row.Detail += "响应不足以确认可用性。核对请求地址、代理和实际错误正文。"
	}
	if matched := regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,100}$`).MatchString(code); matched {
		row.Detail += " 错误码：" + code + "。"
	}
	return row
}

func probeWithClient(ctx context.Context, url string, chat bool, client *http.Client) finding {
	method := "GET"
	if chat {
		method = "HEAD"
	}
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return finding{"官方端点连通性", "需处理", "请求地址无效。", ""}
	}
	resp, err := client.Do(req)
	if err != nil {
		return transportFinding(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return finding{"官方端点连通性", "需处理", "读取响应时中断，尚未完成连通性验证。", ""}
	}
	row := classifyHTTP(resp.StatusCode, body, true)
	row.Title = "官方端点连通性"
	if chat && (resp.StatusCode == 200 || resp.StatusCode == 302 || resp.StatusCode == 405) {
		row.State = "通过"
		row.Detail = fmt.Sprintf("HTTP %d。匿名 HEAD 收到响应；未验证登录、模型生成或流式连接。", resp.StatusCode)
	}
	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/html") || strings.HasPrefix(strings.TrimSpace(strings.ToLower(string(body))), "<html") {
		row.State = "需处理"
		row.Detail = fmt.Sprintf("HTTP %d，收到网页响应，可能是登录页、代理或访问拦截页，不能视为 API 正常。", resp.StatusCode)
	}
	for _, key := range []string{"X-Request-Id", "Retry-After"} {
		value := resp.Header.Get(key)
		if regexp.MustCompile(`^[a-zA-Z0-9_., :+/-]{1,128}$`).MatchString(value) {
			row.Detail += " " + key + "：" + value + "。"
		}
	}
	return row
}

func explainError(text string) string {
	// Never echo arbitrary logs: they can contain tokens, prompts and private paths.
	status := 0
	if match := regexp.MustCompile(`\b(400|401|403|404|408|429|500|502|503|504)\b`).FindString(text); match != "" {
		status, _ = strconv.Atoi(match)
	}
	body := []byte(text)
	for start := 0; start < len(text); start++ {
		if text[start] != '{' {
			continue
		}
		var value struct {
			Error struct{ Code, Type, Message string }
		}
		if json.NewDecoder(strings.NewReader(text[start:])).Decode(&value) == nil && (value.Error.Code != "" || value.Error.Type != "" || value.Error.Message != "") {
			body, _ = json.Marshal(value)
			break
		}
	}
	row := classifyHTTP(status, body, false)
	lower := strings.ToLower(text)
	if strings.Contains(lower, "at capacity") || strings.Contains(lower, "overloaded") {
		row = classifyHTTP(status, []byte(`{"error":{"code":"server_is_overloaded"}}`), false)
	} else if status == 0 && strings.Contains(lower, "timeout") {
		row.Detail = "连接或响应超时。需区分代理、DNS、TLS 和流式中断；尚无服务端证据，不能判断账号被封。"
	} else if status == 0 && !strings.Contains(row.Detail, "错误码") {
		row.Detail = "证据不足，暂时无法判断。请提供 HTTP 状态码、error.code/type、请求 ID 或明确的超时信息；不要粘贴密钥。"
	}
	if id := regexp.MustCompile(`(?i)(?:x-request-id|request[_ -]?id)["\s:=]+([a-zA-Z0-9_-]{1,128})`).FindStringSubmatch(text); len(id) > 1 {
		row.Detail += " 请求 ID：" + id[1] + "。"
	}
	row.Detail = strings.ReplaceAll(row.Detail, "HTTP 0。", "未提供 HTTP 状态码。")
	return "报错解读（只分析你提供的内容）\n" + row.Detail + "\n这不是一次实际请求验证，也不会自动修改配置。"
}

func retestSummary(rows []finding) string {
	count := 0
	for _, r := range rows {
		if r.State == "需处理" {
			count++
		}
	}
	if count > 0 {
		return fmt.Sprintf("自动复测：仍有 %d 项需要处理，不能确认故障已恢复。", count)
	}
	return "自动复测：本次可检查的项目未发现明显异常。实际鉴权、模型生成及流式稳定性未验证，请重新打开故障程序试用。"
}

func findingsText(rows []finding) string {
	var out strings.Builder
	for _, r := range rows {
		fmt.Fprintf(&out, "【%s】%s\n%s\n\n", r.State, r.Title, r.Detail)
	}
	return out.String()
}

func postOperation(ctx context.Context, message string, scan func(context.Context) []finding) string {
	if ctx.Err() != nil {
		return message + "\n已停止；自动复测未完成，不能确认恢复。"
	}
	rows := scan(ctx)
	if ctx.Err() != nil {
		return message + "\n已停止；自动复测未完成，不能确认恢复。"
	}
	return message + "\n\n" + retestSummary(rows) + "\n\n" + findingsText(rows)
}
