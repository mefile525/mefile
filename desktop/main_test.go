package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestAnonymousResponses(t *testing.T) {
	for _, tc := range []struct {
		status     int
		chat, good bool
	}{{401, false, true}, {405, true, true}, {403, true, false}, {429, false, false}} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" {
				t.Error("unexpected credential")
			}
			w.WriteHeader(tc.status)
		}))
		row := probe(context.Background(), s.URL, tc.chat)
		s.Close()
		if (row.State == "通过") != tc.good {
			t.Fatal(tc, row)
		}
	}
}
func TestEndpointRepair(t *testing.T) {
	if !wrongBase("https://proxy.example/v1") || wrongBase(apiBase+"/") || wrongBase("") {
		t.Fatal("endpoint detection")
	}
}

func TestRepairAndUndo(t *testing.T) {
	original := "https://test.invalid"
	t.Setenv("OPENAI_BASE_URL", original)
	stored := original
	d := doctor{readBase: func(context.Context) (string, error) { return stored, nil }, writeBase: func(_ context.Context, v string) error { stored = v; return nil }}
	ctx := context.Background()
	rows := d.scan(ctx, "api")
	if rows[len(rows)-1].Action != "base" {
		t.Fatal(rows)
	}
	if _, err := d.fix(ctx, "base"); err != nil || stored != apiBase {
		t.Fatal(err, stored)
	}
	stored = "changed elsewhere"
	if _, err := d.fix(ctx, "undo"); err == nil {
		t.Fatal("overwrote external change")
	}
	stored = apiBase
	if _, err := d.fix(ctx, "undo"); err != nil || stored != original {
		t.Fatal(err, stored)
	}
}

func TestLineAttribution(t *testing.T) {
	add := func(s *samples, ip, code string) { s.add(time.Now(), reading{value: ip}, reading{value: code}) }
	var s samples
	add(&s, "8.8.8.8", "401")
	add(&s, "1.1.1.1", "401")
	add(&s, "1.1.1.1", "401")
	if s.changes != 1 || !strings.Contains(s.summary(nil), "出口地址有变化") {
		t.Fatal(s)
	}
	config := []finding{{Title: "API 密钥", State: "需处理"}}
	if !strings.Contains(s.summary(config), "本机配置") {
		t.Fatal(s)
	}
	s.add(time.Now(), reading{timeout: true}, reading{timeout: true})
	if s.timeouts != 2 || s.joint != 1 || !strings.Contains(s.summary(config), "间歇不稳") {
		t.Fatal(s)
	}
	add(&s, "1.1.1.1", "403")
	if s.changes != 1 || s.apiFails != 1 || s.unexpected != 1 {
		t.Fatal(s)
	}
	if strings.Contains(strings.Join(s.lines, ""), "1.1.1.1") {
		t.Fatal("raw IP")
	}
}

// Run explicitly to check the real three-minute schedule and OS networking helpers.
func TestLiveLine(t *testing.T) {
	if os.Getenv("AI_DOCTOR_LIVE_TEST") != "1" {
		t.Skip("opt-in network test")
	}
	d := doctor{readBase: storedBase}
	callbacks := 0
	last := ""
	stability(context.Background(), &d, "api", func(s string) { callbacks++; last = s })
	if callbacks != rounds || !strings.Contains(last, "13 / 13") {
		t.Fatal("incomplete schedule")
	}
	if strings.Contains(last, "出口有效 0 次") || strings.Contains(last, "OpenAI 连接失败 13 次") {
		t.Fatalf("live acceptance requires at least one response from each host: %s", last)
	}
	t.Log(last)
}

// Native events go through AppKit's standard event loop.
func TestMacWindowFlow(t *testing.T) {
	if runtime.GOOS != "darwin" || os.Getenv("AI_DOCTOR_WINDOW_TEST") != "1" {
		t.Skip("opt-in native window checks")
	}
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "https://example.invalid")
	original := macWindow
	defer func() { macWindow = original }()
	for _, kind := range []string{"scan", "exit", "cmdQ", "close", "activeExit", "thanks"} {
		t.Run(kind, func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "passed")
			encoded, _ := json.Marshal(marker)
			tick := `
  steps++;
  if(steps===5){
   if(testKind==='scan'){mode.selectItemAtIndex(1);postClick(controls[1])}
   if(testKind==='exit')postClick(controls[8]);
   if(testKind==='close')win.standardWindowButton(0).performClick(null);
   if(testKind==='cmdQ'){
    const e=$.NSEvent.keyEventWithTypeLocationModifierFlagsTimestampWindowNumberContextCharactersCharactersIgnoringModifiersIsARepeatKeyCode(10,$.NSMakePoint(0,0),1<<20,0,win.windowNumber,null,'q','q',false,12);app.postEventAtStart(e,false);
   }
   if(testKind==='activeExit')emit('line-api');
   if(testKind==='thanks')postClick(controls[12]);
  }
  if(testKind==='activeExit' && steps===10)postClick(controls[8]);
  if(testKind==='thanks' && steps===10 && auxiliary.length===1 && auxiliary[0].visible){
   $('passed').writeToFileAtomicallyEncodingError(marker,true,4,null);auxiliary[0].close;postClick(controls[8]);
  }
  if(testKind==='scan' && state.Follow && state.Text.indexOf('API 密钥')>=0){
   $('passed').writeToFileAtomicallyEncodingError(marker,true,4,null);postClick(controls[8]);testKind='done';
  }
  if(steps>100){app.terminate(null)}
  `
			start := `
  var steps=0,marker=MARKER,testKind=KIND;
  function postClick(b){
   const f=b.frame,pt=$.NSMakePoint(f.origin.x+f.size.width/2,f.origin.y+f.size.height/2);
   for(const type of [1,2]){
    const e=$.NSEvent.mouseEventWithTypeLocationModifierFlagsTimestampWindowNumberContextEventNumberClickCountPressure(type,pt,0,$.NSProcessInfo.processInfo.systemUptime,win.windowNumber,null,1,1,1);
    app.postEventAtStart(e,false);
   }
  }
  `
			start = strings.ReplaceAll(start, "MARKER", string(encoded))
			start = strings.ReplaceAll(start, "KIND", strconv.Quote(kind))
			// Exits are observed by returning from native within the deadline.
			macWindow = strings.ReplaceAll(original, "/*TEST_START*/", start)
			macWindow = strings.ReplaceAll(macWindow, "/*TEST_TICK*/", tick)
			begin := time.Now()
			if err := native(); err != nil {
				t.Fatal(err)
			}
			if time.Since(begin) > 12*time.Second {
				t.Fatal("window failed to exit promptly")
			}
			if kind == "scan" || kind == "thanks" {
				if _, err := os.Stat(marker); err != nil {
					t.Fatal("mouse scan did not complete")
				}
			}
		})
	}
}
