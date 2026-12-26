# Tries the bar beside the running Duskgrass for about 20 seconds, then ends the test Duskgrass hard and checks that the Windows taskbar comes back.
# Waits until the PC has been idle for 20 seconds. Clicks and types nothing. pwsh -File test\bar.ps1 [Duskgrass-bar.exe]
param([string]$exe = 'Duskgrass.exe')
Add-Type @'
using System; using System.Text; using System.Runtime.InteropServices;
public static class B {
  [StructLayout(LayoutKind.Sequential)] public struct R { public int L, T, Rt, Bt; }
  [StructLayout(LayoutKind.Sequential)] public struct I { public uint Size, Time; }
  [StructLayout(LayoutKind.Sequential)] public struct A { public uint Size; public IntPtr W; public uint C, E; public R Rc; public IntPtr P; }
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern IntPtr FindWindow(string c, string t);
  [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
  [DllImport("user32.dll")] static extern bool GetWindowRect(IntPtr h, out R r);
  [DllImport("user32.dll")] static extern bool SystemParametersInfo(uint a, uint b, out R r, uint f);
  [DllImport("user32.dll")] static extern bool GetLastInputInfo(ref I i);
  [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetClassName(IntPtr h, StringBuilder s, int n);
  [DllImport("shell32.dll")] static extern IntPtr SHAppBarMessage(uint m, ref A a);
  public static double Idle() { var i = new I(); i.Size = 8; GetLastInputInfo(ref i); return unchecked((uint)Environment.TickCount - i.Time) / 1000.0; }
  public static string Rect(string c) { R r; var h = FindWindow(c, null); if (h == IntPtr.Zero) return "none"; GetWindowRect(h, out r); return r.L + "," + r.T + "," + r.Rt + "," + r.Bt + (IsWindowVisible(h) ? " visible" : " hidden"); }
  public static string Work() { R r; SystemParametersInfo(0x30, 0, out r, 0); return r.L + "," + r.T + "," + r.Rt + "," + r.Bt; }
  public static long Auto() { var a = new A(); a.Size = (uint)Marshal.SizeOf(typeof(A)); return SHAppBarMessage(4, ref a).ToInt64(); }
  public static string Front() { var s = new StringBuilder(99); GetClassName(GetForegroundWindow(), s, 99); return s.ToString(); }
}
'@
function Show($when) { "$when | taskbar $([B]::Rect('Shell_TrayWnd')) | bar $([B]::Rect('FieldBar')) | free space $([B]::Work()) | auto-hide $([B]::Auto()) | front $([B]::Front())" }
$dir = Split-Path $PSScriptRoot; $file = Join-Path $dir $exe; $until = (Get-Date).AddMinutes(8)
while ([B]::Idle() -lt 20) { if ((Get-Date) -gt $until) { 'The PC was in use the whole time, nothing was tried'; exit 3 }; Start-Sleep 2 }
Show 'before'
$p = Start-Process $file '--apart --wallpaper "--browser=--remote-debugging-port=9377 --remote-debugging-address=127.0.0.1"' -PassThru
Start-Sleep 9; Show 'with the bar'
Add-Type -AssemblyName System.Drawing; $b = [Drawing.Bitmap]::new(1920, 60); $g = [Drawing.Graphics]::FromImage($b); $g.CopyFromScreen(0, 1020, 0, 0, $b.Size); $b.Save("$PSScriptRoot\on-pc-bar.png"); $g.Dispose()
$colours = @{}; for ($x = 0; $x -lt 1920; $x += 3) { for ($y = 14; $y -lt 60; $y += 3) { $colours[$b.GetPixel($x, $y).ToArgb()] = 1 } }; "different colours on the bar as the screen shows it: $($colours.Count) (an empty bar has 1)"
node "$PSScriptRoot\barpage.js"
$mine = Get-CimInstance Win32_Process -Filter "Name='$exe'"; "processes: $(@($mine).Count), guard: $([bool]($mine | ? CommandLine -match '--guard='))"
Start-Sleep 5; Show 'still'
Stop-Process -Id $p.Id -Force; Start-Sleep 5; Show 'after ending it hard'
"left behind: $(@(Get-Process ([IO.Path]::GetFileNameWithoutExtension($exe)) -EA 0).Count) processes, note file $(Test-Path "$dir\data\taskbar.txt")"
$p = Start-Process $file '--apart --wallpaper' -PassThru; Start-Sleep 7; Show 'second start'
Start-Process $file '--apart --quit'; Start-Sleep 4; Show 'after closing it properly'
"left behind: $(@(Get-Process ([IO.Path]::GetFileNameWithoutExtension($exe)) -EA 0).Count) processes, note file $(Test-Path "$dir\data\taskbar.txt")"
if (-not [B]::IsWindowVisible([B]::FindWindow('Shell_TrayWnd', $null)) -or (Test-Path "$dir\data\taskbar.txt")) { 'THE TASKBAR IS NOT BACK: running the guard by hand'; Start-Process $file '--guard=1' -Wait; Show 'after the guard' }
