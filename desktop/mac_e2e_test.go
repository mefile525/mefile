package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMacCompleteJourney(t *testing.T) {
	if runtime.GOOS != "darwin" || os.Getenv("AI_DOCTOR_WINDOW_TEST") != "1" {
		t.Skip("explicit native Mac test")
	}
	root := t.TempDir()
	home := filepath.Join(root, "codex-home")
	os.Mkdir(home, 0700)
	originalConfig := []byte("model_provider=\"fixture\"\n[model_providers.fixture]\nname=\"fixture\"\nwire_api=\"responses\"\nrequires_openai_auth=true\nsupports_websockets=true\n[features]\nrespect_system_proxy=false\n")
	os.WriteFile(filepath.Join(home, "config.toml"), originalConfig, 0600)
	t.Setenv("HOME", root)
	t.Setenv("CODEX_HOME", home)
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "https://example.invalid")
	source, _ := os.Getwd()
	t.Setenv("AI_DOCTOR_RESOURCE_DIR", source)
	python, e := exec.LookPath("python3")
	if e != nil {
		t.Fatal(e)
	}
	t.Setenv("AI_DOCTOR_PYTHON", python)
	saved := macWindow
	defer func() { macWindow = saved }()
	macWindow = strings.ReplaceAll(saved, "const a=$.NSAlert.alloc.init;", "const a=$.NSAlert.alloc.init;latestAlert=a;")
	macWindow = strings.ReplaceAll(macWindow, "const panel=$.NSSavePanel.savePanel;", "const panel=$.NSSavePanel.savePanel;latestSave=panel;panel.directoryURL=$.NSURL.fileURLWithPath(testRoot);")
	macWindow = strings.ReplaceAll(macWindow, "refresh();win.makeKeyAndOrderFront", "$.NSRunLoop.mainRunLoop.addTimerForMode(timer,$.NSModalPanelRunLoopMode);refresh();win.makeKeyAndOrderFront")
	start := `
 var stage=0,ticks=0,latestAlert=null,latestSave=null,deadline=Date.now()+60000;
 var testRoot=ROOT,homeDir=HOME_DIR;
 function trace(text){$(text).writeToFileAtomicallyEncodingError(testRoot+'/trace.txt',true,4,null)}
 function advance(n){stage=n;trace('stage '+n)}
 function postClick(b){
  const f=b.frame;
  const pt=$.NSMakePoint(f.origin.x+f.size.width/2,f.origin.y+f.size.height/2);
  for(const type of [1,2]){
   const event=$.NSEvent.mouseEventWithTypeLocationModifierFlagsTimestampWindowNumberContextEventNumberClickCountPressure(type,pt,0,$.NSProcessInfo.processInfo.systemUptime,b.window.windowNumber,null,1,1,1);
   app.postEventAtStart(event,false);
  }
 }
 function postReturn(){
  for(const type of [10,11]){
   const e=$.NSEvent.keyEventWithTypeLocationModifierFlagsTimestampWindowNumberContextCharactersCharactersIgnoringModifiersIsARepeatKeyCode(type,$.NSMakePoint(0,0),0,$.NSProcessInfo.processInfo.systemUptime,latestSave.windowNumber,null,'\r','\r',false,36);
   app.postEventAtStart(e,false);
  }
 }
 function modalTitle(){const w=app.modalWindow;if(!latestAlert||!w||w.isNil())return '';return ObjC.unwrap(latestAlert.messageText)}
 function answer(title){const buttons=latestAlert.buttons;for(let i=0;i<Number(buttons.count);i++){const b=buttons.objectAtIndex(i);if(ObjC.unwrap(b.title)===title){b.performClick(null);return}}throw Error('button missing '+title)}
 `
	encoded, _ := json.Marshal(root)
	start = strings.ReplaceAll(start, "ROOT", string(encoded))
	encoded, _ = json.Marshal(home)
	start = strings.ReplaceAll(start, "HOME_DIR", string(encoded))
	tick := `
 ticks++;
 if(Date.now()>deadline){trace('timeout stage '+stage);app.terminate(null);return}
 if(stage===0&&ticks>4){advance(1);mode.selectItemAtIndex(1);postClick(controls[1]);return}
 if(stage===1&&state.Follow){advance(2);postClick(controls[7]);return}
 if(stage===2&&modalTitle()==='Codex 系统代理'){advance(3);answer('取消');return}
 if(stage===3&&app.modalWindow.isNil()){advance(4);postClick(controls[11]);return}
 if(stage===4&&modalTitle()==='诊断与修复工具'){
  latestAlert.accessoryView.selectItemAtIndex(2);advance(5);answer('继续');return
 }
 if(stage===5&&modalTitle()==='Codex 配置目录'){
  latestAlert.accessoryView.stringValue=homeDir;advance(6);answer('继续');return
 }
 if(stage===6&&modalTitle()==='关闭 WebSocket 做 HTTP 对照'){advance(7);answer('确认');return}
 if(stage===7&&!state.Busy&&state.Text.indexOf('已更新')>=0){advance(8);postClick(controls[11]);return}
 if(stage===8&&modalTitle()==='诊断与修复工具'){
  latestAlert.accessoryView.selectItemAtIndex(3);advance(9);answer('继续');return
 }
 if(stage===9&&modalTitle()==='Codex 配置目录'){
  latestAlert.accessoryView.stringValue=homeDir;advance(10);answer('继续');return
 }
 if(stage===10&&modalTitle()==='备份与恢复（选择版本）'){advance(19);answer('确认');return}
 if(stage===19&&modalTitle()==='备份与恢复'){advance(20);answer('查看并恢复');return}
 if(stage===20&&modalTitle()==='确认恢复所选版本'){advance(11);answer('确认');return}
 if(stage===11&&!state.Busy&&state.Text.indexOf('已按所选版本恢复')>=0){advance(12);postClick(controls[9]);return}
 if(stage===12&&state.Text.indexOf('报告已保存')>=0){
  if(!state.ReportPath||controls[13].hidden)throw Error('report reveal button missing');
  advance(18);postClick(controls[13]);return
 }
 if(stage===18&&state.Text.indexOf('已打开报告所在文件夹')>=0){advance(16);postClick(controls[12]);return}
 if(stage===16&&auxiliary.length===1&&auxiliary[0].visible){
  auxiliary[0].close;trace('passed');stage=17;postClick(controls[8]);return
 }
 `
	macWindow = strings.ReplaceAll(macWindow, "/*TEST_START*/", start)
	macWindow = strings.ReplaceAll(macWindow, "/*TEST_TICK*/", tick)
	e = native()
	trace, _ := os.ReadFile(filepath.Join(root, "trace.txt"))
	t.Log("journey", string(trace))
	if e != nil {
		t.Fatal(e)
	}
	if string(trace) != "passed" {
		t.Fatal("journey incomplete")
	}
	restored, _ := os.ReadFile(filepath.Join(home, "config.toml"))
	if string(restored) != string(originalConfig) {
		t.Fatal("config did not restore exactly")
	}
	reports, _ := filepath.Glob(filepath.Join(root, "Downloads", "AI自检报告", "*.txt"))
	if len(reports) != 1 {
		t.Fatal("missing exported report", reports)
	}
	report, e := os.ReadFile(reports[0])
	if e != nil || !strings.Contains(string(report), "HTTP 传输对照") || !strings.Contains(string(report), "恢复代理修复备份") {
		t.Fatal("export incomplete", e)
	}
}
