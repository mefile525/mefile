ObjC.import('AppKit')
function run(args){
 const app=$.NSApplication.sharedApplication;
 app.setActivationPolicy(0);
 const rect=(x,y,w,h)=>$.NSMakeRect(x,y,w,h);
 const win=$.NSWindow.alloc.initWithContentRectStyleMaskBackingDefer(rect(0,0,740,580),7,2,false);
 win.title='AI 自检 v0.3.0';win.releasedWhenClosed=false;win.center;
 const root=win.contentView,controls={};
 function label(text,x,y,w,size){
  const f=$.NSTextField.labelWithString(text);f.frame=rect(x,y,w,size+14);
  f.font=$.NSFont.systemFontOfSize(size);root.addSubview(f);return f
 }
 label('AI 自检',24,518,610,27);
 label('检测、修复和验证 AI 开发环境。',25,491,400,14);
 const mode=$.NSPopUpButton.alloc.initWithFramePullsDown(rect(22,440,140,34),false);
 mode.addItemsWithTitles(['Codex 命令行','OpenAI API']);root.addSubview(mode);
 const meter=$.NSProgressIndicator.alloc.initWithFrame(rect(24,425,692,12));
 meter.indeterminate=false;meter.minValue=0;meter.maxValue=13;root.addSubview(meter);
 const sc=$.NSScrollView.alloc.initWithFrame(rect(24,81,692,343));
 sc.hasVerticalScroller=true;sc.borderType=2;
 const out=$.NSTextView.alloc.initWithFrame(rect(0,0,664,340));
 out.editable=false;out.selectable=true;out.verticallyResizable=true;
 out.textContainer.widthTracksTextView=true;out.textContainerInset=$.NSMakeSize(10,10);
 out.font=$.NSFont.systemFontOfSize(15);sc.documentView=out;root.addSubview(sc);
 let state={},last='';
 const emit=cmd=>$.NSFileHandle.fileHandleWithStandardOutput.writeData($(cmd+'\n').dataUsingEncoding(4));
 const modes=()=>Number(mode.indexOfSelectedItem)===0?'codex':'api';
 const names={base:'恢复官方地址',undo:'撤销地址修改',login:'打开官方登录'};
 function ask(title,text,cancel){
  const a=$.NSAlert.alloc.init;a.messageText=title;a.informativeText=text;a.addButtonWithTitle('确认');
  if(cancel)a.addButtonWithTitle('取消');return Number(a.runModal)===1000
 }
 const toolChoices=[
 ['重连与代理深入检查','reconnect-check'],
 ['修复 Codex 代理继承','reconnect-fix'],
 ['关闭 WebSocket 做 HTTP 对照','reconnect-http'],
 ['备份与恢复（选择版本）','backup-list'],
 ['解读实际错误信息','explain-error'],
 ['Codex 启动与数据库检查','db-check'],
 ['数据库完整性检查','db-health'],
 ['数据库修复预览','db-preview'],
 ['执行数据库校验修复','db-fix'],
 ['回填历史记录索引','db-backfill'],
 ['恢复损坏的状态数据库','db-recover'],
 ['重建状态数据库','db-reset'],
 ['项目检查 → 修复 → 验证','project-repair'],
 ['生成 GitHub CI 修复工作流','ci-generate']
 ];
 function input(title,description,initial){
  const a=$.NSAlert.alloc.init;a.messageText=title;a.informativeText=description;
  const f=$.NSTextField.alloc.initWithFrame(rect(0,0,480,28));f.stringValue=initial||'';a.accessoryView=f;
  a.addButtonWithTitle('继续');a.addButtonWithTitle('取消');
  if(Number(a.runModal)!==1000)return null;return ObjC.unwrap(f.stringValue)
 }
 function chooseFolder(){
  const p=$.NSOpenPanel.openPanel;p.canChooseFiles=false;p.canChooseDirectories=true;p.allowsMultipleSelection=false;p.showsHiddenFiles=true;
  if(Number(p.runModal)!==1)return null;return ObjC.unwrap(p.URL.path)
 }
 function tools(){
  const a=$.NSAlert.alloc.init;a.messageText='诊断与修复工具';
  a.informativeText='选择操作。数据库写入前会先备份，请先退出 Codex。项目修复在独立副本中执行。';
  const picker=$.NSPopUpButton.alloc.initWithFramePullsDown(rect(0,0,440,30),false);
  picker.addItemsWithTitles(toolChoices.map(x=>x[0]));a.accessoryView=picker;
  a.addButtonWithTitle('继续');a.addButtonWithTitle('取消');
  if(Number(a.runModal)!==1000)return;
  const chosen=toolChoices[Number(picker.indexOfSelectedItem)],cmd=chosen[1],event={Cmd:cmd};
  if(cmd==='explain-error'){explain();return}
  if(cmd==='project-repair'||cmd==='ci-generate'){
   if(cmd==='project-repair'){event.Path=chooseFolder();if(event.Path===null)return;}
   event.Validation=input('验证命令','请填写项目使用的测试命令。命令会执行项目代码。项目修复会将副本代码和失败日志交给已登录的 Codex。','python3 -m unittest');
   if(event.Validation===null)return;
   if(cmd==='ci-generate'){
    const save=$.NSSavePanel.savePanel;save.nameFieldStringValue='codex-repair.yml';
    if(Number(save.runModal)!==1)return;event.Path=ObjC.unwrap(save.URL.path);
   }else{event.Rounds=3}
  }else{
   event.Home=input('Codex 配置目录','留空使用当前 CODEX_HOME 或用户目录下的 .codex。','');
   if(event.Home===null)return;
  }
  const mutation=['reconnect-fix','reconnect-http','reconnect-restore','db-fix','db-backfill','db-recover','db-reset'].includes(cmd);
  const detail=cmd==='project-repair'?'将复制选定的项目，最多修复 3 轮，并在副本运行你填写的命令。会使用本机 Codex 的登录与额度。':
   cmd==='ci-generate'?'保存工作流文件。启用时需要 GitHub Secret OPENAI_API_KEY。默认只处理可信 main 分支，生成补丁供人工检查。':
   mutation?'即将修改选定 Codex 的配置或数据库，执行前会备份。数据库操作请先保存并完全退出 Codex；重建数据库会让 Codex 重新建立索引。':
   '将读取配置并进行诊断。网络检查会访问代理端口和服务端点。';
  if(!ask(chosen[0],detail,true))return;
  emit(JSON.stringify(event))
 }
 function explain(){
  const text=input('解读报错','粘贴 HTTP 状态码、error.code/type 或错误正文。不要粘贴密钥、登录凭据或完整会话。只在本机分析，不发请求。','');
  if(text!==null)emit(JSON.stringify({Cmd:'explain-error',ErrorText:text}))
 }
 function backups(items,home){
  const a=$.NSAlert.alloc.init;a.messageText='备份与恢复';
  a.informativeText='选择要恢复的版本。恢复前检查备份校验和当前文件，拒绝覆盖后来的修改。数据库恢复请先退出 Codex。恢复前状态也会备份。';
  const picker=$.NSPopUpButton.alloc.initWithFramePullsDown(rect(0,0,640,30),false);
  picker.addItemsWithTitles(items.map(x=>(x.Restorable?'':'[不可自动恢复] ')+x.Label));a.accessoryView=picker;
  a.addButtonWithTitle('查看并恢复');a.addButtonWithTitle('取消');
  if(Number(a.runModal)!==1000)return;
  const selected=items[Number(picker.indexOfSelectedItem)];
  if(!selected.Restorable){ask('无法自动恢复','该备份已使用、尚未完成或缺少校验。当前文件保持原样，请核对报告和备份目录。',false);return}
  if(ask('确认恢复所选版本',selected.Label+'\n目标目录：'+selected.Root+'\n恢复后会自动执行对应只读复查；实际使用需重新打开 Codex 验证。',true))emit(JSON.stringify({Cmd:'backup-restore',Home:home||'',BackupID:selected.ID}))
 }
 const auxiliary=[];
 function thanks(){
  const w=$.NSWindow.alloc.initWithContentRectStyleMaskBackingDefer(rect(0,0,700,540),15,2,false);
  w.title='开源致谢与许可证';w.releasedWhenClosed=false;w.center;
  const sc=$.NSScrollView.alloc.initWithFrame(rect(0,0,700,540));sc.hasVerticalScroller=true;sc.autoresizingMask=18;
  const text=$.NSTextView.alloc.initWithFrame(rect(0,0,680,540));text.editable=false;text.selectable=true;
  text.font=$.NSFont.systemFontOfSize(14);text.textContainerInset=$.NSMakeSize(16,16);
  text.string=$.NSString.stringWithContentsOfFileEncodingError(args[1],4,null);
  text.verticallyResizable=true;text.textContainer.widthTracksTextView=true;
  sc.documentView=text;w.contentView.addSubview(sc);w.makeKeyAndOrderFront(null);auxiliary.push(w)
 }

 function click(tag){
 if(tag===11){tools();return}
 if(tag===12){thanks();return}
  if(tag===8){app.terminate(null);return}
  if(tag===9){emit(JSON.stringify({Cmd:'export'}));return}
  if(tag===13){emit('reveal-report');return}
  if(tag===14){explain();return}
  if(tag===10){const home=input('备份与恢复','留空使用当前 CODEX_HOME 或用户目录下的 .codex；也可填写需要管理的 Codex 目录。','');if(home!==null)emit(JSON.stringify({Cmd:'backup-list',Home:home}));return}
  if(tag===7){
   const a=$.NSAlert.alloc.init;a.messageText='Codex 系统代理';
   a.informativeText='先备份 Codex 用户配置，再修改 respect_system_proxy。请先保存工作。验证修改后将正常退出并重新打开运行中的 Codex 桌面应用。';
   for(const text of ['取消','启用并重启','关闭并重启'])a.addButtonWithTitle(text);
   const n=Number(a.runModal);if(n===1001||n===1002)emit(n===1001?'proxy-on':'proxy-off');return
  }
  if(tag===6){out.string='选择开始自检或检测梯子稳定性。';controls[4].hidden=true;controls[5].hidden=true;meter.hidden=true;return}
  if(tag===5){if(ask('排查仍未解决？','请先按报告处理，换已知稳定的网络复测，并用另一台设备对照。已确认只有这台电脑持续失败？',true))ask('最后可考虑重装系统','先备份文件和账号恢复方式，再请维护人员评估。重装无法保证更换或稳定公网出口。',false);return}
  if(tag===4&&!ask(names[state.Action],state.Action==='base'?'将当前用户登录环境中的 OPENAI_BASE_URL 改为官方地址。重启受影响的应用后生效，本次运行可撤销。':state.Action==='undo'?'恢复之前的服务地址？':'启动 Codex 官方登录流程？',true))return
  const cmd=({1:modes(),2:'line-'+modes(),3:'stop',4:state.Action})[tag];if(cmd){emit(cmd);if(tag!==3){controls[1].enabled=false;controls[2].enabled=false}}
 }
 ObjC.registerSubclass({name:'AIDoctorWindowTarget',methods:{'pressed:':{types:['void',['id']],implementation:function(sender){click(Number(sender.tag))}}}});
 const target=$.AIDoctorWindowTarget.alloc.init;mode.target=target;mode.action="pressed:";mode.tag=6;
 const bar=$.NSMenu.alloc.initWithTitle('AI 自检');
 const appMenu=$.NSMenu.alloc.initWithTitle('AI 自检');
 const appItem=$.NSMenuItem.alloc.init;bar.addItem(appItem);appItem.submenu=appMenu;
 const quitItem=appMenu.addItemWithTitleActionKeyEquivalent('退出 AI 自检','pressed:','q');
 quitItem.tag=8;quitItem.target=target;app.mainMenu=bar;
 function button(tag,text,x,y,w){
  const b=$.NSButton.alloc.initWithFrame(rect(x,y,w,32));b.title=text;b.bezelStyle=1;
  b.target=target;b.action='pressed:';b.tag=tag;root.addSubview(b);controls[tag]=b
 }
 button(13,'显示报告',560,530,145);
 button(14,'解读报错',440,530,116);
 button(11,'诊断与修复工具…',440,490,165);button(12,'开源致谢',610,490,96);
 button(1,'开始自检',168,440,112);button(2,'检测梯子稳定性',284,440,155);button(3,'停止',446,440,78);
 button(7,'Codex 系统代理…',528,440,178);button(4,'修复',20,26,160);button(5,'排查后仍有问题',184,26,164);
 button(8,'退出',626,26,80);
 button(9,'导出报告',364,26,120);button(10,'备份与恢复',490,26,128);
 function refresh(){
  const raw=ObjC.unwrap($.NSString.stringWithContentsOfFileEncodingError(args[0],4,null));if(!raw||raw===last)return;
  const v=JSON.parse(raw);last=raw;state=v;out.string=v.Text;
  controls[14].enabled=!v.Busy;controls[13].hidden=!v.ReportPath;controls[13].enabled=!v.Busy;controls[11].enabled=!v.Busy;controls[7].enabled=!v.Busy;controls[9].enabled=!v.Busy;controls[10].enabled=!v.Busy;mode.enabled=!v.Busy;controls[1].enabled=!v.Busy;controls[2].enabled=!v.Busy;
  meter.hidden=!v.Line;meter.doubleValue=v.Completed||0;controls[3].hidden=!v.Busy;controls[4].hidden=!v.Action;controls[4].title=names[v.Action]||'修复';controls[5].hidden=!v.Follow;
  if(!v.Busy&&v.Backups&&v.Backups.length)backups(v.Backups,v.BackupHome);
 }
 ObjC.registerSubclass({name:'AIDoctorLifecycle',methods:{
  'tick:':{types:['void',['id']],implementation:function(){refresh();/*TEST_TICK*/}},
  'windowWillClose:':{types:['void',['id']],implementation:function(){app.terminate(null)}}
 }});
 const lifecycle=$.AIDoctorLifecycle.alloc.init;
 win.delegate=lifecycle;
 const timer=$.NSTimer.scheduledTimerWithTimeIntervalTargetSelectorUserInfoRepeats(0.15,lifecycle,'tick:',null,true);
 refresh();win.makeKeyAndOrderFront(null);app.activateIgnoringOtherApps(true);
 /*TEST_START*/
 app.run;
 timer.invalidate;
}
