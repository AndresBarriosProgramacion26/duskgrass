# Waits until the PC has been idle for 30 seconds, closes the running Duskgrass, runs the sign-in and key tests on Duskgrass-try.exe and starts Duskgrass again.
# When both pass, the new version takes the place of the old one. Nothing is set up for sign-in here. Everything it says goes to test\all.log.
param([string]$Exe = 'Duskgrass-try.exe', [switch]$Icons) # -Icons turns the small tray icons on together with the new version
$dir = Split-Path $PSScriptRoot; $log = "$PSScriptRoot\all.log"; Set-Content $log "waiting $(Get-Date)"; function Say { $input | Out-File $log -Append -Encoding utf8 }
Add-Type 'using System; using System.Runtime.InteropServices; public static class Z { [StructLayout(LayoutKind.Sequential)] public struct I { public uint Size, Time; } [DllImport("user32.dll")] static extern bool GetLastInputInfo(ref I i); public static double Idle() { var i = new I(); i.Size = 8; GetLastInputInfo(ref i); return unchecked((uint)Environment.TickCount - i.Time) / 1000.0; } }'
function Notice($text, $seconds) { Start-Process pwsh -WindowStyle Hidden -PassThru -ArgumentList '-NoProfile', '-STA', '-File', "`"$PSScriptRoot\notice.ps1`"", '-Text', "`"$text`"", '-Seconds', $seconds }
# Says so on the screen first. Any key or mouse movement in those 15 seconds puts the test off until the PC is idle again.
$until = (Get-Date).AddMinutes(45)
$go = $false; while (-not $go) {
  while ([Z]::Idle() -lt 30) { if ((Get-Date) -gt $until) { 'GAVE UP: the PC was in use the whole time' | Say; exit }; Start-Sleep 2 }
  $n = Notice 'Duskgrass is about to close for a test, up to 15 minutes. Move the mouse to put it off.' 15; $go = $true
  for ($i = 0; $i -lt 32; $i++) { Start-Sleep -Milliseconds 500; if ([Z]::Idle() -lt 5) { $go = $false; 'put off: the PC is in use' | Say; break } }
  Stop-Process -Id $n.Id -EA 0
}
$note = Notice "Testing Duskgrass. It comes back by itself around $((Get-Date).AddMinutes(15).ToString('h:mm tt')). Please leave the keys alone." 900
# The program had another name before. Until the new one has passed once, the old one is what runs, and it stays as the fallback.
$first = -not (Test-Path "$dir\Duskgrass.exe"); $cur = if ($first) { "$dir\Field.exe" } else { "$dir\Duskgrass.exe" }
function Real { Get-CimInstance Win32_Process -Filter "Name='Duskgrass.exe' OR Name='Duskgrass-good.exe' OR Name='Field.exe'" | ? CommandLine -notmatch '--guard=' }
"started $(Get-Date)" | Say; $was = [bool](Real); "Duskgrass was running: $was" | Say
$onGood = [bool](Get-Process Duskgrass-good -EA 0) # the one in place was given up on; the good copy already stands by
Start-Process $cur '--quit'; for ($i = 0; $i -lt 20 -and (Get-Process Duskgrass, Duskgrass-good, Field -EA 0); $i++) { Start-Sleep 1 }
$k = pwsh -NoProfile -STA -File "$PSScriptRoot\keys.ps1" $Exe; $k | Say # first, while nobody is there: it needs the front for itself
node "$PSScriptRoot\new.js" $Exe | Say
node "$PSScriptRoot\flowreal.js" $Exe | Say
node "$PSScriptRoot\pc.js" $Exe | Say
node "$PSScriptRoot\claudereal.js" $Exe | Say
node "$PSScriptRoot\chainreal.js" $Exe | Say
node "$PSScriptRoot\serverreal.js" $Exe | Say
node "$PSScriptRoot\pc-did.js" $Exe | Say
$a = pwsh -NoProfile -File "$PSScriptRoot\signin.ps1" $Exe; $a | Say
$b = pwsh -NoProfile -STA -File "$PSScriptRoot\binds.ps1" $Exe; $b | Say; $ok3 = ($b -join "`n") -match 'KEYS FOR EACH APP PASSED: True'
$a = $a -join "`n"; $k = $k -join "`n"
$ok1 = $a -match 'cover gone after ms: \d+ \| 0,0,1920,1032' -and ([regex]::Matches($a, 'came back after')).Count -eq 3 -and $a -match 'broken 4 times: did not come back' -and $a -match 'left behind: 0 processes \| own taskbar note False'
$ok2 = ([regex]::Matches($k, 'Start opens.*? \| front FieldWindow')).Count -eq 5 -and ([regex]::Matches($k, 'Start closes.*? \| front (?!FieldWindow|Windows\.UI)')).Count -eq 4 -and $k -match 'Esc \| front (?!FieldWindow|Windows\.UI)'
$c = Get-Command claude -EA 0; if (-not $c) { $c = Get-Command "$env:USERPROFILE\.local\bin\claude.exe" -EA 0 }; "claude on the command line: $(if ($c) { "$($c.Source) | $(& $c.Source --version 2>&1)" } else { 'not found' })" | Say
"SIGN-IN PASSED: $ok1 | START KEY PASSED: $ok2" | Say
# started through Explorer, so that Duskgrass does not run inside whichever app ran this script
if ($ok1 -and $k -match 'Win\+` opens \| front FieldWindow') { # the Start key is off until the person turns it on, so it does not hold this back
  Copy-Item $cur "$dir\before\old-builds\$((Get-Item $cur).BaseName)-$((Get-FileHash $cur -Algorithm MD5).Hash.Substring(0, 8).ToLower()).exe" -Force
  # the version that worked stands by: the new one gives way to it if it keeps failing
  if (-not $onGood) { Copy-Item $cur "$dir\Duskgrass-good.exe" -Force }
  if ($first) { Copy-Item "$dir\$Exe" "$dir\Duskgrass.exe" -Force; Set-Content "$dir\Start Duskgrass.cmd" (((Get-Content "$dir\Start Field.cmd" -Raw) -replace 'Field', 'Duskgrass')) } else { Copy-Item "$dir\$Exe" "$dir\Duskgrass-new.exe" -Force }
  if ($Icons) { $j = Get-Content "$dir\data\settings.json" -Raw | ConvertFrom-Json; $j | Add-Member tray $true -Force; [IO.File]::WriteAllText("$dir\data\settings.json", ($j | ConvertTo-Json -Compress)) }
  if ($ok3) { $f = "$dir\data\me\binds.json"; $j = if (Test-Path $f) { Get-Content $f -Raw | ConvertFrom-Json } else { [pscustomobject]@{} }; $j | Add-Member on $true -Force; [IO.File]::WriteAllText($f, ($j | ConvertTo-Json -Depth 9)); 'keys for each app turned on' | Say }
  'new version put in place' | Say } else { 'the old version runs again' | Say }
explorer.exe $(if (Test-Path "$dir\Duskgrass.exe") { "$dir\Start Duskgrass.cmd" } else { "$dir\Start Field.cmd" }); Start-Sleep 15; Stop-Process -Id $note.Id -EA 0
Add-Type -AssemblyName System.Drawing; $b = [Drawing.Bitmap]::new(1920, 1080); $g = [Drawing.Graphics]::FromImage($b); $g.CopyFromScreen(0, 0, 0, 0, $b.Size); $s = [Drawing.Bitmap]::new($b, 960, 540); $s.Save("$PSScriptRoot\on-pc-now.jpg", [Drawing.Imaging.ImageFormat]::Jpeg)
"running now: $((Real).CommandLine) | sign-in entry: $((Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -EA 0).Duskgrass)" | Say
"DONE $(Get-Date)" | Say
