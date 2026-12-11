$ErrorActionPreference='Stop'
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
[Windows.Forms.Application]::EnableVisualStyles()
$form=[Windows.Forms.Form]::new()
$form.Text='AI 自检 v0.3.0'
$form.ClientSize=[Drawing.Size]::new(740,580)
$form.MinimumSize=[Drawing.Size]::new(756,619)
$form.StartPosition='CenterScreen'
$form.Font=[Drawing.Font]::new('Microsoft YaHei UI',10)
function Place($control,$x,$y,$w,$h){
 $control.SetBounds($x,$y,$w,$h);$form.Controls.Add($control)
}
function Btn($text,$x,$y,$w){
 $b=[Windows.Forms.Button]::new();$b.Text=$text;Place $b $x $y $w 36;return $b
}
$title=[Windows.Forms.Label]::new();$title.Text='AI 自检';$title.Font=[Drawing.Font]::new('Microsoft YaHei UI',22);Place $title 24 16 650 46
$sub=[Windows.Forms.Label]::new();$sub.Text='检测、修复和验证 AI 开发环境。';Place $sub 26 68 400 24
$tools=Btn '诊断与修复工具…' 432 62 170
$thanks=Btn '开源致谢' 610 62 100
$choices=@(
 @('重连与代理深入检查','reconnect-check'),
 @('修复 Codex 代理继承','reconnect-fix'),
 @('关闭 WebSocket 做 HTTP 对照','reconnect-http'),
 @('备份与恢复（选择版本）','backup-list'),
 @('解读实际错误信息','explain-error'),
 @('Codex 启动与数据库检查','db-check'),
 @('数据库完整性检查','db-health'),
 @('数据库修复预览','db-preview'),
 @('执行数据库校验修复','db-fix'),
 @('回填历史记录索引','db-backfill'),
 @('恢复损坏的状态数据库','db-recover'),
 @('重建状态数据库','db-reset'),
 @('项目检查 → 修复 → 验证','project-repair'),
 @('生成 GitHub CI 修复工作流','ci-generate')
)
function AskText($title,$description,$initial){
 $d=[Windows.Forms.Form]::new();$d.Text=$title;$d.ClientSize=[Drawing.Size]::new(580,180);$d.StartPosition='CenterParent';$d.Font=$form.Font
 $label=[Windows.Forms.Label]::new();$label.Text=$description;$label.SetBounds(15,10,550,70)
 $entryBox=[Windows.Forms.TextBox]::new();$entryBox.Text=$initial;$entryBox.SetBounds(15,85,550,26)
 $ok=[Windows.Forms.Button]::new();$ok.Text='继续';$ok.DialogResult='OK';$ok.SetBounds(350,127,95,32)
 $cancel=[Windows.Forms.Button]::new();$cancel.Text='取消';$cancel.DialogResult='Cancel';$cancel.SetBounds(455,127,95,32)
 $d.Controls.AddRange(@($label,$entryBox,$ok,$cancel));$d.AcceptButton=$ok;$d.CancelButton=$cancel
 $value=$null;if($d.ShowDialog($form) -eq 'OK'){$value=$entryBox.Text};$d.Dispose();return $value
}
$tools.Add_Click({
 $d=[Windows.Forms.Form]::new();$d.Text='诊断与修复工具';$d.ClientSize=[Drawing.Size]::new(500,160);$d.StartPosition='CenterParent';$d.Font=$form.Font
 $list=[Windows.Forms.ComboBox]::new();$list.DropDownStyle='DropDownList';$list.SetBounds(15,20,470,35)
 foreach($entry in $choices){[void]$list.Items.Add($entry[0])};$list.SelectedIndex=0
 $ok=[Windows.Forms.Button]::new();$ok.Text='继续';$ok.DialogResult='OK';$ok.SetBounds(275,95,95,32)
 $cancel=[Windows.Forms.Button]::new();$cancel.Text='取消';$cancel.DialogResult='Cancel';$cancel.SetBounds(380,95,95,32)
 $d.Controls.AddRange(@($list,$ok,$cancel));$d.AcceptButton=$ok;$d.CancelButton=$cancel
  $selectionResult=$d.ShowDialog($form);$index=$list.SelectedIndex;$d.Dispose();if($selectionResult -ne 'OK'){return}
 $cmd=$choices[$index][1]; $toolRequest=@{Cmd=$cmd}
 if($cmd -eq 'explain-error'){ExplainError;return}
 if($cmd -eq 'project-repair' -or $cmd -eq 'ci-generate'){
  if($cmd -eq 'project-repair'){
  $folder=[Windows.Forms.FolderBrowserDialog]::new();$folder.Description='选择 Git 项目根目录'
  if($folder.ShowDialog($form) -ne 'OK'){$folder.Dispose();return}
   $toolRequest.Path=$folder.SelectedPath;$folder.Dispose()
  }
  $validation=AskText '验证命令' '命令会运行项目代码。修复会将副本代码和失败日志交给已登录的 Codex，请核对后继续。' 'python -m unittest'
  if($null -eq $validation){return}; $toolRequest.Validation=$validation; $toolRequest.Rounds=3
  if($cmd -eq 'ci-generate'){
   $save=[Windows.Forms.SaveFileDialog]::new();$save.Filter='YAML 工作流|*.yml';$save.FileName='codex-repair.yml'
   if($save.ShowDialog($form) -ne 'OK'){$save.Dispose();return}; $toolRequest.Path=$save.FileName;$save.Dispose()
  }
 }else{
  $homePath=AskText 'Codex 配置目录' '留空使用当前 CODEX_HOME 或用户目录下的 .codex。' ''
  if($null -eq $homePath){return}; $toolRequest.Home=$homePath
 }
 $message='将读取配置并诊断。网络检查会访问代理端口和服务端点。'
 if($cmd -eq 'project-repair'){$message='将在项目副本中执行命令，最多修复 3 轮。会使用本机 Codex 的登录与额度。'}
 if($cmd -eq 'ci-generate'){$message='保存 CI 工作流。启用时需配置 GitHub Secret OPENAI_API_KEY。默认只处理可信 main 分支，输出补丁供检查。'}
 if($cmd -in @('reconnect-fix','reconnect-http','reconnect-restore','db-fix','db-backfill','db-recover','db-reset')){$message='即将修改配置或数据库，执行前会备份。数据库操作请先保存并完全退出 Codex。重建会让 Codex 重新建立索引。'}
 if([Windows.Forms.MessageBox]::Show($form,$message,$choices[$index][0],'OKCancel') -eq 'OK'){Emit ( $toolRequest|ConvertTo-Json -Compress)}
})
$thanks.Add_Click({
 $w=[Windows.Forms.Form]::new();$w.Text='开源致谢与许可证';$w.ClientSize=[Drawing.Size]::new(700,540);$w.StartPosition='CenterParent'
 $text=[Windows.Forms.RichTextBox]::new();$text.Dock='Fill';$text.ReadOnly=$true;$text.Font=$form.Font
 $text.Text=[IO.File]::ReadAllText($env:AI_DOCTOR_CREDITS);$w.Controls.Add($text);[void]$w.ShowDialog($form);$w.Dispose()
})

$mode=[Windows.Forms.ComboBox]::new();$mode.DropDownStyle='DropDownList';$mode.Items.AddRange(@('Codex 命令行','OpenAI API'));$mode.SelectedIndex=0;Place $mode 24 106 145 36
$scan=Btn '开始自检' 180 102 110
$line=Btn '检测梯子稳定性' 300 102 150
$stop=Btn '停止' 462 102 76
$proxy=Btn 'Codex 系统代理…' 540 102 170
$proxy.Add_Click({
 $choice=[Windows.Forms.MessageBox]::Show($form,'是：启用 respect_system_proxy。否：关闭。取消：保留现状。请先保存工作，验证修改前自动备份配置，修改后将正常退出并重新打开运行中的 Codex 桌面应用。','Codex 系统代理','YesNoCancel','Question','Button3')
 if($choice -eq 'Yes'){Emit 'proxy-on'}elseif($choice -eq 'No'){Emit 'proxy-off'}
})
$meter=[Windows.Forms.ProgressBar]::new();$meter.Maximum=13;Place $meter 24 144 692 8
$meter.Anchor='Top,Left,Right'
$result=[Windows.Forms.RichTextBox]::new();$result.ReadOnly=$true;$result.BackColor=[Drawing.Color]::White;$result.DetectUrls=$false
Place $result 24 154 692 342
$result.Anchor='Top,Bottom,Left,Right'
$fix=Btn '修复' 24 516 150
$help=Btn '排查后仍有问题' 184 516 170
$export=Btn '导出报告' 364 516 115
$restore=Btn '恢复配置' 486 516 115
$exitButton=Btn '退出' 610 516 98
$export.Anchor=$restore.Anchor=$exitButton.Anchor='Bottom,Left'
$export.Add_Click({
 $dialog=[Windows.Forms.SaveFileDialog]::new();$dialog.Filter='文字报告|*.txt|JSON 报告|*.json';$dialog.FileName='AI自检报告.txt'
 if($dialog.ShowDialog($form) -eq 'OK'){Emit (@{Cmd='export';Path=$dialog.FileName}|ConvertTo-Json -Compress)}
 $dialog.Dispose()
})
$restore.Add_Click({
 $homePath=AskText '备份与恢复' '留空使用当前 CODEX_HOME 或 .codex，也可填写需要管理的目录。' ''
 if($null -ne $homePath){Emit (@{Cmd='backup-list';Home=$homePath}|ConvertTo-Json -Compress)}
})
$restore.Text='备份与恢复'
$explain=Btn '解读报错' 610 16 100
$explain.Add_Click({ExplainError})
function ExplainError{
 $value=AskText '解读报错' '粘贴状态码、error.code/type 或错误正文。不要粘贴密钥或登录凭据。只在本机分析。' ''
 if($null -ne $value){Emit (@{Cmd='explain-error';ErrorText=$value}|ConvertTo-Json -Compress)}
}
function ShowBackups($items,$homePath){
 $d=[Windows.Forms.Form]::new();$d.Text='备份与恢复';$d.ClientSize=[Drawing.Size]::new(760,180);$d.StartPosition='CenterParent';$d.Font=$form.Font
 $hint=[Windows.Forms.Label]::new();$hint.Text='选择版本。恢复会核对文件是否后来修改；数据库恢复请先退出 Codex。';$hint.SetBounds(15,10,730,35)
 $list=[Windows.Forms.ComboBox]::new();$list.DropDownStyle='DropDownList';$list.SetBounds(15,52,730,35)
 foreach($item in $items){$prefix='';if(!$item.Restorable){$prefix='[不可自动恢复] '};[void]$list.Items.Add($prefix+$item.Label)};$list.SelectedIndex=0
 $ok=[Windows.Forms.Button]::new();$ok.Text='查看并恢复';$ok.DialogResult='OK';$ok.SetBounds(495,123,120,32)
 $cancel=[Windows.Forms.Button]::new();$cancel.Text='取消';$cancel.DialogResult='Cancel';$cancel.SetBounds(630,123,110,32)
 $d.Controls.AddRange(@($hint,$list,$ok,$cancel));$d.AcceptButton=$ok;$d.CancelButton=$cancel
 $answer=$d.ShowDialog($form);$index=$list.SelectedIndex;$d.Dispose();if($answer -ne 'OK'){return}
 $selected=$items[$index]
 if(!$selected.Restorable){[void][Windows.Forms.MessageBox]::Show($form,'备份已使用、未完成或缺少校验，不能自动恢复。请核对报告和备份目录。','无法自动恢复');return}
 $message=$selected.Label+"`n目标目录："+$selected.Root+"`n恢复前状态会备份，恢复后自动复测。实际使用请重新打开 Codex 验证。"
 if([Windows.Forms.MessageBox]::Show($form,$message,'确认恢复所选版本','OKCancel') -eq 'OK'){Emit (@{Cmd='backup-restore';Home=$homePath;BackupID=$selected.ID}|ConvertTo-Json -Compress)}
}
$exitButton.Add_Click({$form.Close()})
$fix.Anchor='Bottom,Left';$help.Anchor='Bottom,Left'
$labels=@{base='恢复官方地址';undo='撤销地址修改';login='打开官方登录'}
function Emit($s){[Console]::Out.WriteLine($s);[Console]::Out.Flush()}
function ModeName{if($mode.SelectedIndex -eq 0){return 'codex'};return 'api'}
$scan.Add_Click({$result.Text='正在检测，请稍候…';Emit (ModeName)})
$line.Add_Click({Emit ('line-'+(ModeName))})
$stop.Add_Click({Emit 'stop'})
$fix.Add_Click({
 $a=$script:state.Action
 $text=@{base='将当前用户的 OPENAI_BASE_URL 改为官方地址。重启受影响的应用后生效，本次运行可撤销。';undo='恢复之前的服务地址？';login='启动 Codex 官方登录流程？'}[$a]
 if([Windows.Forms.MessageBox]::Show($form,$text,$labels[$a],'OKCancel') -eq 'OK'){Emit $a}
})
$help.Add_Click({
 if([Windows.Forms.MessageBox]::Show($form,'已按报告处理、换网络复测，并确认同一网络只有这台电脑持续失败？','排查仍未解决？','YesNo') -eq 'Yes'){
 [void][Windows.Forms.MessageBox]::Show($form,'先备份文件和账号恢复方式，再请维护人员评估。重装无法保证更换或稳定公网出口。','最后可考虑重装系统')
 }
})
function RefreshView{
 try{$raw=[IO.File]::ReadAllText($env:AI_DOCTOR_VIEW)}catch{return}
 if($raw -eq $script:last){return}
 $script:last=$raw;$script:state=$raw|ConvertFrom-Json
 $s=$script:state;$result.Text=$s.Text.Replace("`n",[Environment]::NewLine)
 $explain.Enabled=$tools.Enabled=$export.Enabled=$restore.Enabled=$proxy.Enabled=$scan.Enabled=$line.Enabled=$mode.Enabled=!$s.Busy;$stop.Visible=$s.Busy;$meter.Visible=$s.Line;$meter.Value=[int]$s.Completed
 $fix.Visible=[bool]$s.Action;if($fix.Visible){$fix.Text=$labels[$s.Action]}
 $help.Visible=$s.Follow
 if(!$s.Busy -and $s.Backups.Count -gt 0){ShowBackups $s.Backups $s.BackupHome}
}
$mode.Add_SelectedIndexChanged({$result.Text='选择开始自检或检测梯子稳定性。';$fix.Visible=$false;$help.Visible=$false;$meter.Visible=$false})
$timer=[Windows.Forms.Timer]::new();$timer.Interval=200;$timer.Add_Tick({RefreshView})
RefreshView;$timer.Start()
[Windows.Forms.Application]::Run($form)
$timer.Dispose();$form.Dispose()
