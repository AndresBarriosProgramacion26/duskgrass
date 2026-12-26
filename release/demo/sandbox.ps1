# What Duskgrass-Sandbox.wsb runs inside Windows Sandbox. release/wsb.py makes it one line of that file, so each
# statement stands on one line here and no double quote is used.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = 'Tls12'
try {
Write-Host 'Duskgrass, in a throwaway copy of Windows. Closing the Sandbox window removes everything.'
Write-Host 'Looking for the newest release...'
$release = (Invoke-RestMethod 'https://api.github.com/repos/REPO/releases') | Where-Object { $_.assets.name -contains 'Duskgrass-Setup.exe' } | Select-Object -First 1
if (-not $release) { throw 'There is no release to download yet.' }
$links = @{}; foreach ($a in $release.assets) { $links[$a.name] = $a.browser_download_url }
if (-not $links['SHA256SUMS.txt']) { throw 'That release has no checksum, so it is not run.' }
$setup = Join-Path $env:TEMP 'Duskgrass-Setup.exe'
Write-Host ('Downloading ' + $release.tag_name + '...')
Invoke-WebRequest $links['Duskgrass-Setup.exe'] -OutFile $setup -UseBasicParsing
$sums = Join-Path $env:TEMP 'SHA256SUMS.txt'; Invoke-WebRequest $links['SHA256SUMS.txt'] -OutFile $sums -UseBasicParsing
$want = Get-Content $sums | Where-Object { $_ -match ' \*?Duskgrass-Setup\.exe$' } | Select-Object -First 1; if (-not $want -or (Get-FileHash $setup -Algorithm SHA256).Hash -ne $want.Split(' ')[0]) { throw 'The download does not match its checksum, so it is not run.' }
$web = 'Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}'
if (-not ((Test-Path ('HKLM:\SOFTWARE\WOW6432Node\' + $web)) -or (Test-Path ('HKCU:\Software\' + $web)))) { Write-Host 'Adding Microsoft WebView2, which the Sandbox lacks...'; $w = Join-Path $env:TEMP 'webview2.exe'; Invoke-WebRequest 'https://go.microsoft.com/fwlink/p/?LinkId=2124703' -OutFile $w -UseBasicParsing; Start-Process $w -ArgumentList '/silent', '/install' -Wait }
Write-Host 'Installing...'
if ((Start-Process $setup -ArgumentList '--install', '--quiet' -Wait -PassThru).ExitCode -ne 0) { throw 'Duskgrass could not be installed.' }
Start-Process (Join-Path $env:LOCALAPPDATA 'Programs\Duskgrass\Duskgrass.exe')
} catch { Write-Host ''; Write-Host ('Stopped: ' + $_.Exception.Message); Read-Host 'Press Enter to close' }
