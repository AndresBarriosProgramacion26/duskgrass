# Presses the real keys against a test copy of Duskgrass, once the PC has been idle for 20 seconds. pwsh -STA -File test\keys.ps1 [Duskgrass-start.exe]
# Opens one small window of its own for the layouts, and stops at once when somebody uses the PC.
param([string]$exe = 'Duskgrass.exe')
Add-Type -AssemblyName System.Windows.Forms
Add-Type @'
using System; using System.Text; using System.Runtime.InteropServices;
public static class K {
  [StructLayout(LayoutKind.Sequential)] public struct R { public int L, T, Rt, B; }
  [StructLayout(LayoutKind.Sequential)] public struct I { public uint Size, Time; }
  [DllImport("user32.dll")] static extern void keybd_event(byte k, byte s, uint f, UIntPtr e);
  [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetClassName(IntPtr h, StringBuilder s, int n);
  [DllImport("user32.dll")] static extern bool GetLastInputInfo(ref I i);
  [DllImport("user32.dll")] static extern bool GetCursorPos(out System.Drawing.Point p);
  [DllImport("dwmapi.dll")] static extern int DwmGetWindowAttribute(IntPtr h, int a, out R r, int n);
  public static double Idle() { var i = new I(); i.Size = 8; GetLastInputInfo(ref i); return unchecked((uint)Environment.TickCount - i.Time) / 1000.0; }
  public static string Front() { var s = new StringBuilder(99); GetClassName(GetForegroundWindow(), s, 99); return s.ToString(); }
  public static string Rect(IntPtr h) { R r; DwmGetWindowAttribute(h, 9, out r, 16); return r.L + "," + r.T + "," + r.Rt + "," + r.B; }
  public static string Mouse() { System.Drawing.Point p; GetCursorPos(out p); return p.ToString(); }
  public static void Press(params byte[] k) { foreach (var x in k) keybd_event(x, 0, Ext(x), UIntPtr.Zero); System.Threading.Thread.Sleep(40); Array.Reverse(k); foreach (var x in k) keybd_event(x, 0, 2 | Ext(x), UIntPtr.Zero); }
  [DllImport("user32.dll")] static extern bool SetForegroundWindow(IntPtr h);
  public static void Take(IntPtr h) { keybd_event(0xE8, 0, 0, UIntPtr.Zero); keybd_event(0xE8, 0, 2, UIntPtr.Zero); SetForegroundWindow(h); }
  static uint Ext(byte k) { return k == 0x5B || (k >= 0x25 && k <= 0x28) ? 1u : 0u; }
}
'@ -ReferencedAssemblies System.Drawing.Primitives, System.Runtime.InteropServices, System.Threading.Thread, System.Runtime
$dir = Split-Path $PSScriptRoot; $until = (Get-Date).AddMinutes(8)
while ([K]::Idle() -lt 20) { if ((Get-Date) -gt $until) { 'The PC was in use the whole time, nothing was tried'; exit 3 }; Start-Sleep 2 }
$mouse = [K]::Mouse(); $f = $null
function Pause2($ms) { $t = (Get-Date).AddMilliseconds($ms); while ((Get-Date) -lt $t) { [Windows.Forms.Application]::DoEvents(); Start-Sleep -m 20 } }
function Try-Keys($name, [byte[]]$k) { if ([K]::Mouse() -ne $mouse) { throw 'Somebody is using the PC, stopped' }; [K]::Press($k); Pause2 1800; "$name | front $([K]::Front()) | my window $([K]::Rect($f.Handle))" }
$p = Start-Process (Join-Path $dir $exe) '--apart --wallpaper' -PassThru
try {
  Start-Sleep 9
  $f = [Windows.Forms.Form]@{ Text = 'Duskgrass key test'; Width = 500; Height = 300; StartPosition = 'CenterScreen' }; $f.Show(); $f.Activate(); [K]::Take($f.Handle); Pause2 800
  "start | front $([K]::Front()) | my window $([K]::Rect($f.Handle))"
  if ([K]::GetForegroundWindow() -ne $f.Handle) { 'My window could not come to the front; the layouts are skipped' } else {
    Try-Keys 'layout left' 0x11,0x12,0x10,0x25; Try-Keys 'layout right' 0x11,0x12,0x10,0x27; Try-Keys 'layout upper right' 0x11,0x12,0x10,0x26; Try-Keys 'layout lower right' 0x11,0x12,0x10,0x28 }
  Try-Keys 'Win+` opens' 0x5B,0xC0; Try-Keys 'Win+` closes' 0x5B,0xC0
  Try-Keys 'Start opens' 0x5B; Try-Keys 'Start closes' 0x5B
  foreach ($n in 1..3) { Try-Keys "Start opens, round $n" 0x5B; Try-Keys "Start closes, round $n" 0x5B }
  Try-Keys 'Start opens again' 0x5B; [K]::Press(0x1B); Pause2 900; "Esc | front $([K]::Front())"
} catch { "$_" } finally {
  if ($f) { $f.Close() }; Start-Process (Join-Path $dir $exe) '--apart --quit'; Start-Sleep 4; if (-not $p.HasExited) { 'Had to be stopped by id'; Stop-Process -Id $p.Id -Force; Start-Sleep 4 }
  "end | front $([K]::Front()) | taskbar note $(Test-Path "$dir\data\taskbar.txt")" }
