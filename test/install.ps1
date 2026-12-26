# Installs, updates and removes Duskgrass for real and compares what is left. Only for a throwaway test machine: it
# writes to this account's programs and registry, so it asks to be told so anywhere but GitHub.
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true' -and $env:DUSKGRASS_LAB -ne 'throwaway') { 'This changes the account it runs in. On a test machine only, set DUSKGRASS_LAB=throwaway'; exit 2 }
$tmp = if ($env:RUNNER_TEMP) { $env:RUNNER_TEMP } else { $env:TEMP }
$work = Join-Path $tmp 'download'; Remove-Item $work -Recurse -Force -EA 0; New-Item $work -ItemType Directory | Out-Null
$dir = Join-Path $env:LOCALAPPDATA 'Programs\Duskgrass'; $exe = "$dir\Duskgrass.exe"; $good = "$dir\Duskgrass-good.exe"
$link = Join-Path ([Environment]::GetFolderPath('Programs')) 'Duskgrass.lnk'
$key = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Duskgrass'; $run = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'
go build -trimpath -ldflags "-H windowsgui" -o "$work\one.exe" .; if ($LASTEXITCODE) { exit 1 }
Copy-Item "$work\one.exe" "$work\two.exe"; Add-Content "$work\two.exe" 'x' -NoNewline   # a second build that differs
$failed = 0
function Check($name, $ok) { "$(if ($ok) { 'ok  ' } else { 'FAIL' }) $name"; if (-not $ok) { $script:failed++ } }
function Do-It($file, $what) { (Start-Process $file "$what --quiet" -Wait -PassThru).ExitCode }
function Hash($p) { if (Test-Path $p) { (Get-FileHash $p).Hash } }

Check 'installs' ((Do-It "$work\one.exe" '--install') -eq 0 -and (Hash $exe) -eq (Hash "$work\one.exe"))
Check 'has a Start menu entry' (Test-Path $link)
Check 'is listed in installed apps' ((Get-ItemProperty $key -EA 0).UninstallString -eq "`"$exe`" --uninstall")
Check 'does not start with Windows unasked' ($null -eq (Get-ItemProperty $run -Name Duskgrass -EA 0))
Check 'updates, keeping the one before' ((Do-It "$work\two.exe" '--install') -eq 0 -and (Hash $exe) -eq (Hash "$work\two.exe") -and (Hash $good) -eq (Hash "$work\one.exe"))
Set-ItemProperty $run -Name Duskgrass -Value "`"$exe`" --wallpaper --signin"   # as the switch in Settings would
New-Item "$dir\data" -ItemType Directory -Force | Out-Null; Set-Content "$dir\data\settings.json" '{}'
Set-Content "$dir\mine.txt" 'not from Duskgrass'
Check 'removes, from the installed program' ((Do-It $exe '--uninstall') -eq 0)
for ($i = 0; $i -lt 40 -and ((Test-Path $exe) -or (Test-Path $good)); $i++) { Start-Sleep -Milliseconds 500 }
Check 'its programs are gone' (-not (Test-Path $exe) -and -not (Test-Path $good))
Check 'its data is gone' (-not (Test-Path "$dir\data"))
Check 'so are the Start menu entry and the listing' (-not (Test-Path $link) -and -not (Test-Path $key))
Check 'and the start with Windows' ($null -eq (Get-ItemProperty $run -Name Duskgrass -EA 0))
Check 'what is not its own stays' (Test-Path "$dir\mine.txt")
Remove-Item "$dir\mine.txt" -EA 0
if ($failed) { "$failed failed"; exit 1 }
