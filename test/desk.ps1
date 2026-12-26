# Helper of desk.js. state: what lies where. click X Y and type TEXT: real mouse and keys, only while Duskgrass itself would get them.
param([string]$do = 'state', [int]$x, [int]$y, [string]$text)
Add-Type @'
using System; using System.Text; using System.Collections.Generic; using System.Runtime.InteropServices;
public static class D {
  [StructLayout(LayoutKind.Sequential)] public struct P { public int X, Y; }
  public delegate bool E(IntPtr h, IntPtr l);
  [DllImport("user32.dll")] static extern bool EnumWindows(E e, IntPtr l);
  [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
  [DllImport("user32.dll")] static extern IntPtr WindowFromPoint(P p);
  [DllImport("user32.dll")] static extern IntPtr GetAncestor(IntPtr h, uint f);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetClassName(IntPtr h, StringBuilder s, int n);
  [DllImport("user32.dll")] static extern bool IsWindowVisible(IntPtr h);
  [DllImport("user32.dll")] public static extern bool GetCursorPos(out P p);
  [DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
  [DllImport("user32.dll")] public static extern void mouse_event(uint f, uint x, uint y, uint d, UIntPtr e);
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
  public static string Name(IntPtr h) { var s = new StringBuilder(200); GetClassName(h, s, 200); return s.ToString(); }
  public static string Under(int x, int y) { P p; p.X = x; p.Y = y; return Name(GetAncestor(WindowFromPoint(p), 2)); }
  public static List<string> Order() { var l = new List<string>(); EnumWindows((h, z) => { if (IsWindowVisible(h)) l.Add(Name(h)); return true; }, IntPtr.Zero); return l; }
}
'@
$null = [D]::SetProcessDPIAware()
$r = @{ front = [D]::Name([D]::GetForegroundWindow()) }
if ($do -eq 'state') { $o = [D]::Order(); $r.field = $o.IndexOf('FieldWindow'); $r.explorer = $o.IndexOf('Progman'); $r.taskbar = $o.IndexOf('Shell_TrayWnd'); $r.windows = $o.Count }
if ($do -eq 'click') {
  $r.under = [D]::Under($x, $y)
  if ($r.under -eq 'FieldWindow') { $p = New-Object D+P; $null = [D]::GetCursorPos([ref]$p); $null = [D]::SetCursorPos($x, $y); Start-Sleep -m 60; [D]::mouse_event(2, 0, 0, 0, [UIntPtr]::Zero); Start-Sleep -m 40; [D]::mouse_event(4, 0, 0, 0, [UIntPtr]::Zero); Start-Sleep -m 60; $null = [D]::SetCursorPos($p.X, $p.Y); $r.done = $true }
}
if ($do -eq 'type' -and $r.front -eq 'FieldWindow') { Add-Type -AssemblyName System.Windows.Forms; [Windows.Forms.SendKeys]::SendWait($text); $r.done = $true }
$r | ConvertTo-Json -Compress
