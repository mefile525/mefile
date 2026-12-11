$ErrorActionPreference='Stop'
[Net.ServicePointManager]::SecurityProtocol=[Net.SecurityProtocolType]::Tls12
$r=[Net.HttpWebRequest]::Create($env:AI_DOCTOR_TARGET)
$r.Timeout=6000
$r.ReadWriteTimeout=6000
$r.AllowAutoRedirect=$false
$r.KeepAlive=$false
try {$response=$r.GetResponse()} catch [Net.WebException] {
 if($_.Exception.Status -eq 'Timeout'){[Console]::WriteLine('timeout');return}
 $response=$_.Exception.Response
 if(!$response){return}
}
try {
 if($env:AI_DOCTOR_TARGET -eq 'https://api.ipify.org'){
  if([int]$response.StatusCode -eq 200){$reader=[IO.StreamReader]::new($response.GetResponseStream());[Console]::WriteLine($reader.ReadLine());$reader.Dispose()}
 }else{[Console]::WriteLine([int]$response.StatusCode)}
}finally{$response.Dispose()}
