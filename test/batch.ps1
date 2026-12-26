# The one unattended PC run for this batch. It runs the Windows-only Go tests (GitHub's Windows machine does not run those),
# the checks that make files, and then all.ps1, which switches to the new version only when sign-in and the Start key pass.
# Build the Go tests where Go is, and put them in test\unit:
#   GOOS=windows go test -c -o test/unit/root.test.exe .      and the same for ./clip and ./headless
# Then: pwsh -NoProfile -File field\test\batch.ps1 -Exe Duskgrass-try.exe -Icons      Everything it says goes to test\batch.log and test\all.log.
param([string]$Exe = 'Duskgrass-try.exe', [switch]$Icons)
$log = "$PSScriptRoot\batch.log"; Set-Content $log "started $(Get-Date)"; function Say { $input | Out-File $log -Append -Encoding utf8 }
$bad = @(); $tests = @(Get-ChildItem "$PSScriptRoot\unit\*.test.exe" -EA 0)
if ($tests.Count -lt 3) { $bad += 'the Windows Go tests are not all in test\unit' }
foreach ($t in $tests) {
  Push-Location $t.DirectoryName; & $t.FullName '-test.v' '-test.timeout=5m' 2>&1 | Say; if ($LASTEXITCODE) { $bad += $t.Name }; Pop-Location
}
$make = node "$PSScriptRoot\pc-make.js" $Exe 2>&1; $make | Say; if (($make -join "`n") -notmatch 'make PASSED: True') { $bad += 'pc-make.js' } # it ends with 0 either way
$rest = @('-Exe', $Exe); if ($Icons) { $rest += '-Icons' }
pwsh -NoProfile -File "$PSScriptRoot\all.ps1" @rest
$all = Get-Content "$PSScriptRoot\all.log" -Raw
if ($all -notmatch 'new version put in place') { $bad += 'all.ps1 kept the old version' }
$wrong = @(($all -split "`n") -match '^\s*(WRONG|FAILED)\b|PASSED: False')
"BATCH CHECKS PASSED: $(-not ($bad.Count -or $wrong.Count))" | Say
$bad | % { "failed: $_" } | Say; $wrong | Say
Get-Content $log -Tail 20
