# Breaks Duskgrass on purpose and watches what comes back. Only for a throwaway test machine: it starts and stops the
# program as if it were in daily use, so it asks to be told so anywhere but GitHub.
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true' -and $env:DUSKGRASS_LAB -ne 'throwaway') { 'This changes the account it runs in. On a test machine only, set DUSKGRASS_LAB=throwaway'; exit 2 }
$tmp = if ($env:RUNNER_TEMP) { $env:RUNNER_TEMP } else { $env:TEMP }
$dir = Join-Path $tmp 'duskgrass'; $exe = "$dir\Duskgrass.exe"; $good = "$dir\Duskgrass-good.exe"
Remove-Item $dir -Recurse -Force -EA 0; New-Item "$dir\data", "$dir\builds" -ItemType Directory -Force | Out-Null
[IO.File]::WriteAllText("$dir\data\settings.json", '{"bar":true}') # the bar has a page of its own, which must not count
# This machine has no taskbar, and the guard would wait 20 seconds for one after every break. A folder where the note of
# how the taskbar was goes makes it leave the taskbar alone.
New-Item "$dir\data\taskbar.txt" -ItemType Directory | Out-Null
foreach ($f in 'works', 'start', 'page', 'hang', 'nopage', 'nobar') {
  go build -tags faults -ldflags "-H windowsgui -X main.fault=$($f -replace 'works', '')" -o "$dir\builds\$f.exe" .
  if ($LASTEXITCODE) { exit 1 }
}
function Ours { Get-CimInstance Win32_Process -Filter "Name LIKE 'Duskgrass%.exe'" | ? { $_.ExecutablePath -like "$dir\*" } }
function Main { Ours | ? CommandLine -notmatch '--guard=' | % { $_.Name } }
function Put($name) { Copy-Item "$dir\builds\$name.exe" $exe -Force; (Get-Item $exe).LastWriteTime = Get-Date }
function Start-It { Start-Process $exe '--wallpaper --signin' }
function Until($seconds, [scriptblock]$what) { $t = [Diagnostics.Stopwatch]::StartNew(); while ($t.Elapsed.TotalSeconds -lt $seconds) { if (& $what) { return $true }; Start-Sleep -Milliseconds 500 }; $false }
function Stop-It {
  if (Test-Path $exe) { Start-Process $exe '--quit' -Wait }
  if (-not (Until 20 { -not (Ours) })) { "     had to be stopped by force: $((Ours).Name -join ', ')"; Ours | % { Stop-Process -Id $_.ProcessId -Force -EA 0 }; Start-Sleep 2 }
}
function Breaks { if (Test-Path "$dir\data\breaks.txt") { @(Get-Content "$dir\data\breaks.txt").Count } else { 0 } }
$failed = 0
function Check($name, $ok, $t) {
  "$(if ($ok) { 'ok  ' } else { 'FAIL' }) $name ($([int]$t.Elapsed.TotalSeconds) s)"
  if (-not $ok) {
    $script:failed++
    "     running: $((Ours | % { "$($_.Name) $($_.CommandLine -replace '^.*\.exe"?', '')" }) -join ' / ')"
    "     breaks noted: $(Breaks) | good copy: $(Test-Path $good) | said: $(Get-Content "$dir\data\said.txt" -EA 0)"
  }
}
try {
  # the first switch: nothing to go back to, so a few tries and then the plain desktop, never a loop
  $t = [Diagnostics.Stopwatch]::StartNew(); Put 'start'; Start-It
  $ok = (Until 120 { (Breaks) -ge 3 -and -not (Ours) }) -and -not (Until 5 { [bool](Ours) })
  Check 'no good copy yet: stops after three more tries' ($ok -and (Breaks) -eq 3 -and -not (Test-Path $good)) $t
  Stop-It

  $t = [Diagnostics.Stopwatch]::StartNew(); Put 'works'; Start-It
  $ok = Until 90 { Test-Path $good }
  Check 'a build that works becomes the good copy' ($ok -and (Main) -eq 'Duskgrass.exe') $t
  Stop-It
  Check 'closed by wish: stays closed' (-not (Until 5 { [bool](Ours) })) $t
  if (-not (Test-Path $good)) { Copy-Item "$dir\builds\works.exe" $good } # so that the rest can still be tried
  $hash = (Get-FileHash $good).Hash

  foreach ($c in @(@('start', 'fails at once'), @('page', 'dies partway'), @('hang', 'hangs before it is ready'), @('nopage', 'has a bar but never its page'), @('nobar', 'shows its page but never its bar'))) {
    Remove-Item "$dir\data\said.txt" -EA 0
    $t = [Diagnostics.Stopwatch]::StartNew(); Put $c[0]; Start-It
    $ok = Until 300 { (Main) -eq 'Duskgrass-good.exe' }
    # and it stays: long enough that a good copy which broke too would show
    if ($ok) { $ok = -not (Until 25 { (Main) -ne 'Duskgrass-good.exe' }) }
    Check "a build that $($c[1]) gives way to the good copy" ($ok -and (Get-FileHash $good).Hash -eq $hash) $t
    Stop-It
  }
  Remove-Item "$dir\data\breaks.txt" -EA 0
  $t = [Diagnostics.Stopwatch]::StartNew(); Put 'works'; Start-It
  $ok = Until 60 { [bool](Ours | ? CommandLine -match '--guard=') }
  Check 'with the good copy this very build, it stands guard itself' ($ok -and (Ours | ? CommandLine -match '--guard=').Name -eq 'Duskgrass.exe') $t
  Stop-It
  # a newer build than the good one is watched by a copy of the good one, and still gives way to it
  $t = [Diagnostics.Stopwatch]::StartNew(); Put 'page'; Start-It
  $ok = Until 60 { [bool](Ours | ? { $_.Name -eq 'Duskgrass-guard.exe' }) }
  Check 'a new build is watched by a copy of the good one' $ok $t
  $ok = Until 300 { (Main) -contains 'Duskgrass-good.exe' }
  Check 'and gives way to the good copy' $ok $t
  Stop-It
} finally { Ours | % { Stop-Process -Id $_.ProcessId -Force -EA 0 } }
if ($failed) { "$failed failed"; exit 1 }
