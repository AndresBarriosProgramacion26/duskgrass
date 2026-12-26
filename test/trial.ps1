# Tries the new parts of Duskgrass-try.exe without pressing a key: notes, putting files away, small icons. Results go to test\trial.log.
param([string]$Exe = 'Duskgrass-try.exe')
$log = "$PSScriptRoot\trial.log"; Set-Content $log "started $(Get-Date) $((Get-FileHash "$(Split-Path $PSScriptRoot)\$Exe" -Algorithm MD5).Hash)"
foreach ($t in 'more', 'tray', 'away', 'notes') { "--- $t" | Out-File $log -Append -Encoding utf8; node "$PSScriptRoot\$t.js" $Exe 2>&1 | Out-File $log -Append -Encoding utf8 }
"DONE $(Get-Date)" | Out-File $log -Append -Encoding utf8
