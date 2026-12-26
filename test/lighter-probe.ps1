<# For a throwaway Windows only, never a PC in use. Finds out what each part of Windows costs and what still works when
   Duskgrass is the desktop from sign-in, with no Explorer. It restarts Windows four times by itself and goes on after each sign-in,
   so the account must sign in without a password. Run as administrator, in the account that signs in:

     powershell -ExecutionPolicy Bypass -File lighter-probe.ps1 -Exe C:\Duskgrass\field\Duskgrass.exe

   Everything it finds goes to C:\lighter-probe: report.txt, one reading a stage, and pictures of the screen.
   The last line of report.txt is LIGHTER PROBE DONE. It puts back what it changed, but use a snapshot all the same. #>
param([Parameter(Mandatory)][string]$Exe, [string]$Stage = 'start', [int]$Settle = 180)
$ErrorActionPreference = 'Stop'
$out = 'C:\lighter-probe'; $null = New-Item $out -ItemType Directory -Force
$logon = 'HKCU:\Software\Microsoft\Windows NT\CurrentVersion\Winlogon'
$run = 'Software\Microsoft\Windows\CurrentVersion\Run'
$startup = [Environment]::GetFolderPath('Startup')
$reports = 'GovernedFeatureUsageProcessing', 'UsageDataFlushing', 'UsageDataReceiver', 'UsageDataReporting'

function Say([string]$text) { Add-Content "$out\report.txt" "$(Get-Date -Format HH:mm:ss) $Stage | $text"; $text }
function Try-It([string]$name, [scriptblock]$do) { try { Say "$name | $(@(& $do) -join '; ')" } catch { Say "$name | FAILED $($_.Exception.Message)" } }
function Go-On([string]$next) {
  $a = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument "-NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -File `"$PSCommandPath`" -Exe `"$Exe`" -Stage $next -Settle $Settle"
  $who = [Security.Principal.WindowsIdentity]::GetCurrent().Name
  $null = Register-ScheduledTask 'Lighter probe' -Action $a -Trigger (New-ScheduledTaskTrigger -AtLogOn -User $who) -Principal (New-ScheduledTaskPrincipal -UserId $who -RunLevel Highest -LogonType Interactive) -Settings (New-ScheduledTaskSettingsSet -ExecutionTimeLimit (New-TimeSpan -Hours 1)) -Force
  Say "next: $next, restarting"
  shutdown.exe /r /t 5
  exit
}
Add-Type -AssemblyName System.Drawing, System.Windows.Forms
Add-Type @'
using System; using System.Text; using System.Runtime.InteropServices; using System.Collections.Generic;
public static class W {
  public struct R { public int L, T, Rt, B; }
  delegate bool Each(IntPtr w, IntPtr p);
  [DllImport("user32.dll")] static extern bool EnumWindows(Each e, IntPtr p);
  [DllImport("user32.dll")] static extern bool IsWindowVisible(IntPtr w);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetClassName(IntPtr w, StringBuilder s, int n);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetWindowText(IntPtr w, StringBuilder s, int n);
  [DllImport("user32.dll")] public static extern IntPtr GetShellWindow();
  [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr w, out uint p);
  [DllImport("user32.dll")] static extern bool SystemParametersInfo(uint a, uint b, out R r, uint f);
  [DllImport("shell32.dll")] static extern int SHQueryUserNotificationState(out int s);
  public static List<string> Open() { var l = new List<string>(); EnumWindows((w, p) => { var c = new StringBuilder(99); var t = new StringBuilder(99); GetClassName(w, c, 99); GetWindowText(w, t, 99); if (IsWindowVisible(w) && t.Length > 0) l.Add(c + "=" + t); return true; }, IntPtr.Zero); return l; }
  public static uint Shell() { uint p = 0; var w = GetShellWindow(); if (w != IntPtr.Zero) GetWindowThreadProcessId(w, out p); return p; }
  public static string Area() { R r; SystemParametersInfo(48, 0, out r, 0); return r.L + "," + r.T + "," + r.Rt + "," + r.B; }
  public static string State() { int s = -1; int h = SHQueryUserNotificationState(out s); return s + " (answer 0x" + h.ToString("x") + ")"; }
}
'@
function Picture([string]$name) {
  $s = [Windows.Forms.Screen]::PrimaryScreen.Bounds; $b = New-Object Drawing.Bitmap $s.Width, $s.Height
  $g = [Drawing.Graphics]::FromImage($b); $g.CopyFromScreen(0, 0, 0, 0, $b.Size); $b.Save("$out\$Stage-$name.png"); $g.Dispose(); $b.Dispose()
}
function Is-Shell { $p = [W]::Shell(); if ($p) { (Get-Process -Id $p).ProcessName } else { 'none' } }
function Wait-For([scriptblock]$test, [int]$seconds) { $t = [Diagnostics.Stopwatch]::StartNew(); while ($t.Elapsed.TotalSeconds -lt $seconds) { if (& $test) { return "after $([int]$t.ElapsedMilliseconds) ms" }; Start-Sleep -Milliseconds 100 }; "not within $seconds s" }
# What the PC costs at rest. Every stage waits the same time after sign-in, so the stages can be compared.
function Read-PC {
  $me = Get-CimInstance Win32_Process -Filter "ProcessId=$PID"; $session = $me.SessionId
  $first = Get-CimInstance Win32_Process -Filter "SessionId=$session" | Where-Object Name -in 'userinit.exe', 'sihost.exe', 'explorer.exe', 'Duskgrass.exe' | Sort-Object CreationDate
  Try-It 'started, seconds after Windows did' { $boot = (Get-CimInstance Win32_OperatingSystem).LastBootUpTime; $first | ForEach-Object { "$($_.Name) $([math]::Round(($_.CreationDate - $boot).TotalSeconds, 1))" } }
  Start-Sleep -Seconds $Settle
  Picture 'rest'
  & "$PSScriptRoot\what-runs.ps1" | Set-Content "$out\$Stage-what-runs.txt"
  Say (Get-Content "$out\$Stage-what-runs.txt" -TotalCount 1)
  Say "desktop: $(Is-Shell) | work area $([W]::Area()) | user state $([W]::State())"
  Try-It 'started by themselves' { foreach ($n in 'user', 'machine', 'folder') { "$n $(Test-Path "$out\$Stage-ran-$n.txt")" } }
}
# Three harmless entries that start with Windows; each writes a file, so it shows whether it was started.
function Mark([string]$next) {
  Set-ItemProperty "HKCU:\$run" 'LighterProbe' "cmd.exe /c echo x>$out\$next-ran-user.txt"
  Set-ItemProperty "HKLM:\$run" 'LighterProbe' "cmd.exe /c echo x>$out\$next-ran-machine.txt"
  "@echo x>$out\$next-ran-folder.txt" | Set-Content "$startup\LighterProbe.cmd"
}
function Policy([string]$key, [string]$name) { $k = "HKLM:\SOFTWARE\Policies\Microsoft\$key"; if (-not (Test-Path $k)) { $null = New-Item $k -Force }; Set-ItemProperty $k $name 0 -Type DWord }

switch ($Stage) {
  'start' {
    if (-not (Test-Path $Exe)) { throw "There is no $Exe" }
    Say "Windows $((Get-CimInstance Win32_OperatingSystem).Caption) $([Environment]::OSVersion.Version)"
    Start-Process $Exe '--setup --wallpaper'; Start-Sleep 40
    Mark 'before'; Go-On 'before'
  }
  'before' {
    Read-PC
    Try-It 'reports off' { $n = 0; foreach ($t in Get-ScheduledTask | Where-Object TaskName -in $reports) { $null = $t | Disable-ScheduledTask; $n++ }; "$n jobs"; Set-Service DiagTrack -StartupType Disabled; Stop-Service DiagTrack -Force; 'DiagTrack' }
    Try-It 'file index off' { Set-Service WSearch -StartupType Disabled; Stop-Service WSearch -Force; (Get-Service WSearch).Status }
    Try-It 'widgets off' { Policy 'Dsh' 'AllowNewsAndInterests'; 'policy set' }
    Try-It 'Edge in the background off' { Policy 'Edge' 'StartupBoostEnabled'; Policy 'Edge' 'BackgroundModeEnabled'; 'policy set' }
    Mark 'small'; Go-On 'small'
  }
  'small' {
    Read-PC
    Set-ItemProperty $logon 'Shell' "`"$Exe`" --wallpaper --signin"
    Mark 'alone'; Go-On 'alone'
  }
  'alone' {
    Read-PC
    $app = 'shell:AppsFolder\Microsoft.WindowsCalculator_8wekyb3d8bbwe!App'
    Try-It 'Store app through the shell' { Start-Process $app; Wait-For { [W]::Open() -match 'Calculator|Rechner' } 20; "desktop $(Is-Shell)" }
    Picture 'store-app'; Get-Process CalculatorApp -ErrorAction SilentlyContinue | Stop-Process -Force
    Try-It 'Settings' { Start-Process 'ms-settings:display'; Wait-For { Get-Process SystemSettings -ErrorAction SilentlyContinue } 20 }
    Start-Sleep 3; Picture 'settings'; Get-Process SystemSettings -ErrorAction SilentlyContinue | Stop-Process -Force
    Try-It 'Notepad' { Start-Process notepad.exe; Wait-For { [W]::Open() -match '^Notepad=' } 20 }
    Start-Sleep 2; Picture 'notepad'
    Try-It 'Open window' {
      $p = Start-Process powershell.exe '-NoProfile -Command "Add-Type -AssemblyName System.Windows.Forms; $d = New-Object Windows.Forms.OpenFileDialog; $d.Title = ''Probe opens''; $d.ShowDialog()"' -PassThru
      Wait-For { [W]::Open() -match 'Probe opens' } 30; Start-Sleep 3; Picture 'open-window'; Stop-Process $p -Force }
    Try-It 'notification' {
      $null = [Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime]
      $x = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent('ToastText01'); $null = $x.GetElementsByTagName('text').Item(0).AppendChild($x.CreateTextNode('Probe notification'))
      [Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\WindowsPowerShell\v1.0\powershell.exe').Show([Windows.UI.Notifications.ToastNotification]::new($x)); 'sent' }
    Start-Sleep 2; Picture 'notification'
    Try-It 'a folder in Explorer' { Start-Process explorer.exe 'C:\Windows'; Wait-For { [W]::Open() -match '^CabinetWClass=' } 20; "desktop $(Is-Shell)" }
    Start-Sleep 2; Picture 'folder'
    Say "programs open: $([W]::Open() -join ' / ')"
    Get-Process explorer -ErrorAction SilentlyContinue | Stop-Process -Force; Start-Sleep 5
    Try-It 'Explorer back, choice still set' { Start-Process explorer.exe; Wait-For { [W]::Shell() -ne 0 } 15; "desktop $(Is-Shell)" }
    Picture 'explorer-1'
    if (-not [W]::Shell()) { Get-Process explorer -ErrorAction SilentlyContinue | Stop-Process -Force; Start-Sleep 5 }
    Remove-ItemProperty $logon 'Shell'
    Try-It 'Explorer back, choice taken out' { if (-not [W]::Shell()) { Start-Process explorer.exe }; Wait-For { [W]::Shell() -ne 0 } 15; "desktop $(Is-Shell)" }
    Start-Sleep 5; Picture 'explorer-2'
    Set-Service WSearch -StartupType Automatic; Set-Service DiagTrack -StartupType Automatic
    foreach ($t in Get-ScheduledTask | Where-Object TaskName -in $reports) { $null = $t | Enable-ScheduledTask }
    foreach ($p in @('Dsh', 'AllowNewsAndInterests'), @('Edge', 'StartupBoostEnabled'), @('Edge', 'BackgroundModeEnabled')) { Remove-ItemProperty "HKLM:\SOFTWARE\Policies\Microsoft\$($p[0])" $p[1] }
    Mark 'back'; Go-On 'back'
  }
  'back' {
    Read-PC
    Remove-ItemProperty "HKCU:\$run", "HKLM:\$run" 'LighterProbe'; Remove-Item "$startup\LighterProbe.cmd"
    Unregister-ScheduledTask 'Lighter probe' -Confirm:$false
    Say 'LIGHTER PROBE DONE'
  }
}
