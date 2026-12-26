# Lists the desktop's own windows in their order, what is in front, and the memory of Duskgrass and its web view. Only reads.
Add-Type -Namespace B -Name U -MemberDefinition @'
[DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern System.IntPtr FindWindowEx(System.IntPtr p, System.IntPtr a, string c, string t);
[DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern int GetClassName(System.IntPtr h, System.Text.StringBuilder s, int n);
[DllImport("user32.dll", EntryPoint="GetWindowLongPtrW")] public static extern System.IntPtr GetLong(System.IntPtr h, int i);
[DllImport("user32.dll")] public static extern bool IsWindowVisible(System.IntPtr h);
[DllImport("user32.dll")] public static extern System.IntPtr GetForegroundWindow();
'@
function ClassOf($h) { $s = [Text.StringBuilder]::new(200); $null = [B.U]::GetClassName($h, $s, 200); "$s" }
$pm = [B.U]::FindWindowEx([IntPtr]::Zero, [IntPtr]::Zero, 'Progman', [NullString]::Value); $kids = @(); $x = [IntPtr]::Zero
while (($x = [B.U]::FindWindowEx($pm, $x, [NullString]::Value, [NullString]::Value)) -ne [IntPtr]::Zero -and $kids.Count -lt 20) { $kids += (ClassOf $x) + $(if (-not [B.U]::IsWindowVisible($x)) { ' (not visible)' }) }
$p = @(Get-CimInstance Win32_Process -Filter "Name='Duskgrass.exe' OR Name='msedgewebview2.exe'" | ? { $_.Name -eq 'Duskgrass.exe' -or $_.CommandLine -like '*field\data\webview*' })
$g = @(Get-Process -Id @($p.ProcessId + 0) -ErrorAction SilentlyContinue | ? Id -ne 0)
[ordered]@{ raised = [bool]([B.U]::GetLong($pm, -20).ToInt64() -band 0x200000); progmanChildren = $kids; front = ClassOf ([B.U]::GetForegroundWindow()); processes = @($p | % Name | group | % { "$($_.Count) $($_.Name)" }) -join ', '; privateMB = [math]::Round(($g | Measure-Object PrivateMemorySize64 -Sum).Sum / 1MB); helperMB = [math]::Round(($g | ? Name -eq 'Duskgrass' | Measure-Object PrivateMemorySize64 -Sum).Sum / 1MB, 1); cpuSeconds = [math]::Round(($g | Measure-Object CPU -Sum).Sum, 1); lively = @(Get-Process Lively* -ErrorAction SilentlyContinue).Count } | ConvertTo-Json -Compress
