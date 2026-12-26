# Read-only. What runs on this PC now and what each program costs: own memory, processor and disk over one minute.
# Starts nothing, changes nothing, needs no administrator rights. Prints program and service names only, no paths or window titles.
# Run it after a few quiet minutes, with no game open:  pwsh -NoProfile -File what-runs.ps1
param([int]$Seconds = 60)
$ErrorActionPreference = 'Stop'
$perf = { Get-CimInstance Win32_PerfRawData_PerfProc_Process | Where-Object { $_.IDProcess -gt 0 -and $_.Name -ne '_Total' } }

$list = Get-CimInstance Win32_Process
$byId = @{}; foreach ($p in $list) { $byId[[int]$p.ProcessId] = $p }
$services = @{}
$running = Get-CimInstance Win32_Service -Filter "State='Running'"
foreach ($s in $running) { $services[[int]$s.ProcessId] += @($s.Name) }

# A web engine process counts for the program that opened it; a service host is named after its services.
function Owner([int]$id, [string]$name) {
  $short = $name -replace '#\d+$'
  if ($short -eq 'svchost') { return 'svchost: ' + ($services[$id] -join ',') }
  $p = $byId[$id]
  if (-not $p) { return $short }
  for ($i = 0; $i -lt 6 -and $p.Name -eq 'msedgewebview2.exe'; $i++) {
    $up = $byId[[int]$p.ParentProcessId]
    if (-not $up -or $up.CreationDate -gt $p.CreationDate) { return 'web engine, owner gone' }
    $p = $up
  }
  if ($p.Name) { $p.Name -replace '\.exe$' } else { $short }
}

$before = @{}; foreach ($p in & $perf) { $before[[int]$p.IDProcess] = $p }
$clock = [Diagnostics.Stopwatch]::StartNew()
Start-Sleep -Seconds $Seconds
$after = & $perf
$took = $clock.Elapsed.TotalSeconds
$cores = [Environment]::ProcessorCount

$rows = foreach ($p in $after) {
  $id = [int]$p.IDProcess; $old = $before[$id]
  $cpu = 0; $io = 0
  if ($old -and $old.CreatingProcessID -eq $p.CreatingProcessID) {
    $cpu = [math]::Max(0, ([double]$p.PercentProcessorTime - [double]$old.PercentProcessorTime) / 1e7 / $took / $cores * 100)
    $io = [math]::Max(0, ([double]$p.IODataBytesPersec - [double]$old.IODataBytesPersec) / 1KB / $took)
  }
  [pscustomobject]@{ Owner = Owner $id $p.Name; MB = $p.WorkingSetPrivate / 1MB; Cpu = $cpu; Io = $io }
}

$os = Get-CimInstance Win32_OperatingSystem
"time $((Get-Date).ToString('s')) | up $([int]((Get-Date) - $os.LastBootUpTime).TotalMinutes) min | build $($os.BuildNumber) | in use $([int](($os.TotalVisibleMemorySize - $os.FreePhysicalMemory) / 1KB)) MB | $(@($rows).Count) processes | $(@($running).Count) services | measured $([int]$took) s"
'own memory MB | processor % of the whole PC | disk and network KB/s | processes | program'
$rows | Group-Object Owner | ForEach-Object {
  [pscustomobject]@{ N = $_.Name; C = $_.Count; M = ($_.Group | Measure-Object MB -Sum).Sum; P = ($_.Group | Measure-Object Cpu -Sum).Sum; I = ($_.Group | Measure-Object Io -Sum).Sum }
} | Sort-Object M -Descending | ForEach-Object { '{0,7:n0} | {1,6:n2} | {2,8:n0} | {3,3} | {4}' -f $_.M, $_.P, $_.I, $_.C, $_.N }
'{0,7:n0} | {1,6:n2} | all together' -f ($rows | Measure-Object MB -Sum).Sum, ($rows | Measure-Object Cpu -Sum).Sum

'--- starts at sign-in (names only)'
foreach ($k in 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run', 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Run', 'HKLM:\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Run') {
  if (-not (Test-Path $k)) { continue }
  $on = $k -replace '\\Software\\(WOW6432Node\\)?Microsoft\\Windows\\CurrentVersion\\Run$', '\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run'
  if ($k -match 'WOW6432Node') { $on += '32' }
  $flags = if (Test-Path $on) { Get-Item $on }
  foreach ($n in (Get-Item $k).GetValueNames()) {
    $f = if ($flags) { $flags.GetValue($n) }
    "$n | $(if ($f -and ($f[0] -band 1)) { 'off' } else { 'on' })"
  }
}
Get-ChildItem ([Environment]::GetFolderPath('Startup')), ([Environment]::GetFolderPath('CommonStartup')) -Filter *.lnk | ForEach-Object { "$($_.BaseName) | shortcut" }
Get-ScheduledTask | Where-Object { $_.State -ne 'Disabled' -and $_.TaskPath -notlike '\Microsoft\*' } | ForEach-Object { "$($_.TaskName -replace 'S-1-5-[\d-]+', '(user)') | task" }
'--- services that start by themselves'
(Get-CimInstance Win32_Service -Filter "StartMode='Auto'" | Sort-Object Name | ForEach-Object { "$($_.Name)$(if ($_.State -ne 'Running') { ' (stopped)' })" }) -join ', '
'WHAT RUNS: done, nothing was changed'
