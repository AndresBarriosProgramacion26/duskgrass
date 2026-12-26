# Runs the one line of the made .wsb with the downloading, starting and registry stood in for, and checks what it does.
#   pwsh test/sandbox.ps1 <made .wsb>
param([Parameter(Mandatory)][string]$Wsb)
$ErrorActionPreference = 'Stop'
[xml]$x = Get-Content $Wsb -Raw
$line = $x.Configuration.LogonCommand.Command
$script = [ScriptBlock]::Create($line.Substring($line.IndexOf('-Command "') + 10).TrimEnd('"'))
$env:TEMP = Join-Path ([IO.Path]::GetTempPath()) ('wsb' + [guid]::NewGuid()); New-Item $env:TEMP -ItemType Directory | Out-Null
$env:LOCALAPPDATA = $env:TEMP
$bad = 0
function check($name, $ok) { if (-not $ok) { $script:bad++ }; Microsoft.PowerShell.Utility\Write-Host ($(if ($ok) { 'ok    ' } else { 'WRONG ' }) + $name) }
function run($case) {
  $global:did = @(); $global:said = @()
  function global:Write-Host($m) { $global:said += $m }
  function global:Read-Host($m) { }
  function global:Invoke-RestMethod { if ($case -eq 'none') { return @() }
    @{ tag_name = 'v0.0.0'; assets = @(@{ name = 'Duskgrass-Setup.exe'; browser_download_url = 'u/exe' }, @{ name = 'Duskgrass-Setup.exe.sha256'; browser_download_url = 'u/sum' }) } }
  function global:Invoke-WebRequest($Uri, $OutFile, [switch]$UseBasicParsing) { $global:did += "get $Uri"
    if ($Uri -eq 'u/sum') { $h = (Get-FileHash ($OutFile -replace '\.sha256$') -Algorithm SHA256).Hash.ToLower(); if ($case -eq 'tampered') { $h = '0' * 64 }; Set-Content $OutFile "$h  Duskgrass-Setup.exe" } else { Set-Content $OutFile 'program' } }
  function global:Test-Path($p) { $case -ne 'noweb' }
  function global:Start-Process($FilePath, $ArgumentList, [switch]$Wait, [switch]$PassThru) { $global:did += "run $(Split-Path $FilePath -Leaf) $ArgumentList"; if ($PassThru) { @{ ExitCode = 0 } } }
  & $script
}
run 'good'; check 'installs quietly, then starts it' (($did -join '|') -match 'run Duskgrass-Setup.exe --install --quiet\|run Duskgrass.exe') ; check 'leaves WebView2 alone when it is there' (-not ($did -match 'fwlink'))
run 'noweb'; check 'adds WebView2 when it is missing, before installing' (($did -join '|') -match 'fwlink.*run webview2.exe /silent /install\|run Duskgrass-Setup')
run 'tampered'; check 'a download that does not match is not run' (-not ($did -match '^run') -and ($said -match 'does not match'))
run 'none'; check 'no release: it says so and downloads nothing' (-not $did -and ($said -match 'no release'))
Remove-Item $env:TEMP -Recurse -Force
Microsoft.PowerShell.Utility\Write-Host "sandbox PASSED: $($bad -eq 0)"; exit [int]($bad -ne 0)
