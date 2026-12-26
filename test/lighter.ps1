<# Switches off each part of "A lighter PC" through Duskgrass's own page address, looks at Windows, brings it back, and checks
   that everything is as it was. Changes Windows for a minute, so only for a throwaway one. Run it as administrator: then
   Windows asks for nothing on the way.
   powershell -ExecutionPolicy Bypass -File test\lighter.ps1 -Exe <full path>\Duskgrass.exe #>
param([Parameter(Mandatory)][string]$Exe)
$ErrorActionPreference = 'Stop'; $bad = 0
function Check($name, $ok, $more) { if ($ok) { "ok     $name" } else { $script:bad++; "WRONG  $name  $more" } }
$jobs = 'Flighting\FeatureConfig', 'Customer Experience Improvement Program', 'Feedback\Siuf'
function Now {   # every switch, as Windows has it
  $l = [ordered]@{}
  foreach ($s in 'WSearch', 'DiagTrack') { $k = Get-ItemProperty "HKLM:\SYSTEM\CurrentControlSet\Services\$s" -EA 0; $l[$s] = "$($k.Start)/$($k.DelayedAutostart)" }
  foreach ($r in 'Dsh|AllowNewsAndInterests', 'Edge|StartupBoostEnabled', 'Edge|BackgroundModeEnabled') { $p, $n = $r -split '\|'; $l[$r] = "$((Get-ItemProperty "HKLM:\SOFTWARE\Policies\Microsoft\$p" -Name $n -EA 0).$n)" }
  foreach ($j in $jobs) { foreach ($t in Get-ScheduledTask -TaskPath "\Microsoft\Windows\$j\" -EA 0) { $l[$t.TaskPath + $t.TaskName] = "$($t.Settings.Enabled)" } }
  foreach ($t in Get-ScheduledTask -TaskPath '\Mozilla\' -EA 0) { $l[$t.TaskPath + $t.TaskName] = "$($t.Settings.Enabled)" }
  $l
}
function Changed($a, $b) { @($b.Keys | ? { $a[$_] -ne $b[$_] } | % { "$_ $($a[$_]) > $($b[$_])" }) }

$note = Join-Path (Split-Path $Exe) 'data\lighter.json'
if ((Test-Path $note) -and (Get-Content $note -Raw).Trim() -ne '{}') { 'Something is switched off already, so this would not start clean'; exit 1 }
$file = Join-Path $env:TEMP "lighter-$PID.txt"; $p = Start-Process $Exe "--serve=$file" -PassThru
try {
  for ($i = 0; $i -lt 100 -and -not ((Test-Path $file) -and (Get-Item $file).Length); $i++) { Start-Sleep -Milliseconds 200 }
  $url = [uri](Get-Content $file -Raw).Trim(); $at = "http://$($url.Authority)"; $jar = New-Object Net.CookieContainer
  $null = Invoke-WebRequest $url -UseBasicParsing -SessionVariable web; $web.Cookies.GetCookies($url) | % { $jar.Add($_) }
  $q = [Net.WebRequest]::Create("$at/events"); $q.CookieContainer = $jar; $q.ReadWriteTimeout = 60000   # the open page
  $page = New-Object IO.StreamReader($q.GetResponse().GetResponseStream())
  function Post($path, $body) { $null = Invoke-WebRequest "$at/$path" -Method Post -Body ($body | ConvertTo-Json) -ContentType 'application/json' -Headers @{ 'X-Field' = '1' } -WebSession $web -UseBasicParsing -TimeoutSec 200 }
  function Yes($what, $name) {
    Post 'do' @{ what = $what; name = $name }
    while ($true) { if ($page.ReadLine() -ne 'event: asks') { continue }; $l = $page.ReadLine().Substring(6) | ConvertFrom-Json; if (@($l).Count -and @($l)[0].id) { break } }
    $a = @($l)[-1]; "       $($a.title) $($a.lines -join '. ')" | Write-Host; Post 'answer' @{ id = $a.id; yes = $true }
  }
  $parts = Invoke-RestMethod "$at/lighter" -WebSession $web
  foreach ($x in $parts) { "       $($x.title): $($x.state), $([math]::Round($x.mem / 1MB)) MB" }
  $first = Now
  foreach ($x in $parts | ? { $_.state -eq 'on' }) {
    $was = Now; Yes 'lighter-off' $x.id; $d = Changed $was (Now); Check "$($x.id) is off" ($d.Count -gt 0) 'nothing changed'; $d | % { "         $_" }
    if ($x.id -eq 'index') { Start-Sleep 5; Check 'the file index stopped' (-not (Get-Process SearchIndexer -EA 0)) }
    Yes 'lighter-back' $x.id; $d = Changed $was (Now); Check "$($x.id) is back exactly as it was" ($d.Count -eq 0) ($d -join '; ')
  }
  foreach ($x in $parts | ? { $_.state -eq 'on' }) { Yes 'lighter-off' $x.id }
  Check 'all are off together' ((Changed $first (Now)).Count -gt 0)
  $b = Start-Process $Exe '--all-back' -Wait -PassThru; $d = Changed $first (Now); Check 'removing Duskgrass brings all of them back' ($b.ExitCode -eq 0 -and $d.Count -eq 0) "code $($b.ExitCode) $($d -join '; ')"
} catch { $bad++; "WRONG  stopped: $($_.Exception.Message) $($_.ErrorDetails.Message)" }
finally { if ($page) { $q.Abort() }; if (-not $p.HasExited) { Stop-Process -Id $p.Id }; Remove-Item $file -EA 0 }
"LIGHTER PASSED: $($bad -eq 0)"
