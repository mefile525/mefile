package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestErrorEvidence(t *testing.T) {
	for _, tc := range []struct {
		status     int
		body, want string
	}{
		{401, `{"error":{"code":"invalid_api_key","message":"bad key"}}`, "鉴权"},
		{401, `{"error":{"message":"IP not authorized"}}`, "白名单"},
		{429, `{"error":{"code":"insufficient_quota"}}`, "额度"},
		{429, `{"error":{"code":"credit_balance_exhausted"}}`, "余额"},
		{429, `{"error":{"code":"project_spend_limit_exceeded"}}`, "支出"},
		{429, `{"error":{"code":"rate_limit_exceeded"}}`, "限流"},
		{429, `{"error":{"code":"slow_down"}}`, "限流"},
		{429, `{"error":{}}`, "不能区分"},
		{503, `{"error":{"code":"server_is_overloaded"}}`, "容量"},
		{403, `{"error":{"message":"denied"}}`, "无法据此认定"},
	} {
		row := classifyHTTP(tc.status, []byte(tc.body), false)
		if row.State != "需处理" || !strings.Contains(row.Detail, tc.want) {
			t.Fatalf("%+v: %+v", tc, row)
		}
	}
	if r := classifyHTTP(401, nil, true); r.State != "通过" || !strings.Contains(r.Detail, "未验证") {
		t.Fatal(r)
	}
	if r := explainError("Selected model is at capacity. Please try a different model."); !strings.Contains(r, "容量") || strings.Contains(r, "IP 被污染") {
		t.Fatal(r)
	}
	if r := explainError("429 sk-secret-123 Bearer abcdef"); strings.Contains(r, "sk-secret") || strings.Contains(r, "abcdef") {
		t.Fatal(r)
	}
}

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestProbeEvidenceAndNoCredentials(t *testing.T) {
	client := &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "" {
			t.Fatal("credential sent")
		}
		return &http.Response{StatusCode: 429, Header: http.Header{"Content-Type": []string{"application/json"}, "X-Request-Id": []string{"req_fixture"}, "Retry-After": []string{"12"}}, Body: io.NopCloser(strings.NewReader(`{"error":{"code":"insufficient_quota"}}`))}, nil
	})}
	r := probeWithClient(context.Background(), "https://fixture.invalid", false, client)
	if !strings.Contains(r.Detail, "额度") || !strings.Contains(r.Detail, "req_fixture") {
		t.Fatal(r)
	}
	client.Transport = fixtureTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/html"}}, Body: io.NopCloser(strings.NewReader("<html>portal</html>"))}, nil
	})
	if r = probeWithClient(context.Background(), "https://fixture.invalid", false, client); r.State == "通过" {
		t.Fatal("portal misclassified", r)
	}
}

func TestRetestDoesNotClaimUsability(t *testing.T) {
	s := retestSummary([]finding{{State: "通过", Title: "匿名端点"}})
	if !strings.Contains(s, "未验证") {
		t.Fatal(s)
	}
	if s = retestSummary([]finding{{State: "需处理"}}); !strings.Contains(s, "仍有") {
		t.Fatal(s)
	}
}

func TestPostOperationRetestsAndCancellation(t *testing.T) {
	count := 0
	scan := func(context.Context) []finding {
		count++
		return []finding{{State: "需处理", Title: "fixture failure"}}
	}
	result := postOperation(context.Background(), "配置已写入", scan)
	if count != 1 || !strings.Contains(result, "仍有") || !strings.Contains(result, "fixture failure") {
		t.Fatal(result, count)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result = postOperation(ctx, "", scan)
	if count != 1 || !strings.Contains(result, "停止") {
		t.Fatal(result, count)
	}
}

func TestPastedErrorInLogAndRequestID(t *testing.T) {
	text := explainError("Request failed HTTP 429: {\"error\":{\"code\":\"credit_balance_exhausted\"}} x-request-id: req_example")
	if !strings.Contains(text, "余额") || !strings.Contains(text, "req_example") {
		t.Fatal(text)
	}
	text = explainError("HTTP 429 {\"error\":{\"code\":\"credit_balance_exhausted\"}} previous retries: 401")
	if !strings.Contains(text, "余额") {
		t.Fatal(text)
	}
}
