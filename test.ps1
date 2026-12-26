# Starts Duskgrass without a window, asks it everything it can answer, and stops it again. Opens no app and changes no setting.
$ErrorActionPreference = 'Stop'
$here = $PSScriptRoot; $u = Join-Path $env:TEMP 'field-url.txt'; Remove-Item $u -ErrorAction SilentlyContinue
$p = Start-Process "$here\Duskgrass.exe" "--serve=$u" -PassThru
$out = [ordered]@{}
try {
  for ($i = 0; $i -lt 50 -and -not (Test-Path $u); $i++) { Start-Sleep -Milliseconds 100 }
  $url = Get-Content $u -Raw; $base = $url.Substring(0, $url.IndexOf('/?'))
  Add-Type -AssemblyName System.Net.Http
  $jar = New-Object System.Net.CookieContainer; $hd = New-Object System.Net.Http.HttpClientHandler; $hd.CookieContainer = $jar
  $c = New-Object System.Net.Http.HttpClient $hd; $c.Timeout = [TimeSpan]::FromSeconds(20)
  $bare = New-Object System.Net.Http.HttpClient
  $out.withoutKey = [int]$bare.GetAsync("$base/").Result.StatusCode
  $out.page = [int]$c.GetAsync($url).Result.StatusCode
  function Post($path, $json, $mark = $true) { $m = New-Object System.Net.Http.HttpRequestMessage 'POST', "$base/$path"; $m.Content = New-Object System.Net.Http.StringContent $json, ([Text.Encoding]::UTF8), 'application/json'; if ($mark) { $m.Headers.Add('X-Field', '1') }; $r = $c.SendAsync($m).Result; "$([int]$r.StatusCode) $($r.Content.ReadAsStringAsync().Result.Trim())" }
  $out.postWithoutMark = Post 'do' '{"what":"map"}' $false
  $out.unknownGame = Post 'do' '{"what":"game","name":"1 & calc"}'
  $out.unknownMode = Post 'do' '{"what":"mode","name":"..\\x"}'
  $out.unknownApp = Post 'do' '{"what":"app","name":"calc.exe"}'
  $out.unknownLink = Post 'do' '{"what":"link","name":"https://example.com"}'
  $out.unknownFolder = Post 'do' '{"what":"folder","name":"C:\\"}'
  Start-Sleep 2; $p.Refresh(); $out.calmPrivateMB = [math]::Round($p.PrivateMemorySize64 / 1MB, 1); $out.calmGoKB = $c.GetStringAsync("$base/memory").Result | ConvertFrom-Json
  $s = $c.GetStreamAsync("$base/events").Result; $r = New-Object System.IO.StreamReader $s
  Start-Sleep -Milliseconds 500; $null = Post 'look' '{"open":true}'
  $end = (Get-Date).AddSeconds(9); $got = @{}
  while ((Get-Date) -lt $end) { $l = $r.ReadLine(); if ($l -like 'event: *') { $k = $l.Substring(7) } elseif ($l -like 'data: *') { $got[$k] = $l.Substring(6) | ConvertFrom-Json } }
  $st = $got.state; $out.state = [ordered]@{ name = $st.name; boot = [DateTimeOffset]::FromUnixTimeMilliseconds($st.boot).ToLocalTime().ToString('s'); hide = $st.hide; needs = @($st.day.needs).Count; events = @($st.day.events).Count; modes = ($st.modes | % { $_.name + $(if ($_.on) { '*' }) }) -join ' '; apps = $st.apps -join ' '; games = ($st.games | % { "$($_.id) $($_.name)" }) -join '; '; drive = $st.drive; notes = $st.notes; warmup = $st.warmup; capture = $st.capture; map = $st.map; web = $st.web }
  $out.pc = $got.pc
  $out.privacy = $c.GetStringAsync("$base/privacy").Result | ConvertFrom-Json | % { "$($_.name): $($_.value)" }
  $n = $c.GetAsync("$base/network").Result; $out.network = "$([int]$n.StatusCode)"   # 404 where there is no list of accounts
  if ($n.IsSuccessStatusCode) { $out.network += " $(@(($n.Content.ReadAsStringAsync().Result | ConvertFrom-Json).accounts).Count) accounts" }
  $null = Post 'look' '{"open":false}'; Start-Sleep 3
  $out.goMemoryKB = $c.GetStringAsync("$base/memory").Result | ConvertFrom-Json; $out.threads = $p.Threads.Count; $out.modules = @($p.Modules).Count
  $p.Refresh(); $out.memoryMB = [math]::Round($p.WorkingSet64 / 1MB, 1); $out.privateMB = [math]::Round($p.PrivateMemorySize64 / 1MB, 1)
  $r.Close(); $s.Close(); $null = $p.WaitForExit(8000); $out.stoppedByItself = $p.HasExited
} catch { $out.error = "$_" } finally { if (-not $p.HasExited) { Stop-Process -Id $p.Id }; Remove-Item $u -ErrorAction SilentlyContinue }
$out | ConvertTo-Json -Depth 6 | Tee-Object "$here\test-result.json"
