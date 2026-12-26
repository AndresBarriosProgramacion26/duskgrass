# Presses keys that follow the app against a test copy of Duskgrass, once the PC has been idle for 20 seconds. pwsh -STA -File test\binds.ps1 [Duskgrass-try.exe]
# Everything goes to one small window of its own, and it stops at once when somebody uses the PC. The person's own list of keys is not touched.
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
$dir = Split-Path $PSScriptRoot; $list = "$dir\data\binds-test.json"; $until = (Get-Date).AddMinutes(8)
while ([K]::Idle() -lt 20) { if ((Get-Date) -gt $until) { 'The PC was in use the whole time, nothing was tried'; exit 3 }; Start-Sleep 2 }
$mouse = [K]::Mouse(); $f = $null; $script:got = @(); $script:raw = @(); $bad = 0
function Pause2($ms) { $t = (Get-Date).AddMilliseconds($ms); while ((Get-Date) -lt $t) { [Windows.Forms.Application]::DoEvents(); Start-Sleep -m 20 } }
function Check($name, $ok) { if (-not $ok) { $script:bad++ }; "$(if ($ok) { 'ok   ' } else { 'WRONG' }) $name | saw: $($script:got -join ', ')$(if (-not $ok) { " | every key, KeyData in hex: $($script:raw -join ' ')" })"; $script:got = @(); $script:raw = @() }
function Tap([byte[]]$k) { if ([K]::Mouse() -ne $mouse) { throw 'Somebody is using the PC, stopped' }; [K]::Press($k); Pause2 400 }
$me = (Get-Process -Id $PID).ProcessName + '.exe'
function Start-Duskgrass($on) { @{ on = $on; sets = @(@{ name = 'Test'; apps = @($me); keys = @(@{ press = 'Alt+D'; send = 'Ctrl+G'; does = 'one' }, @{ press = 'F13'; send = 'Ctrl+K Ctrl+J'; does = 'two' }) }) } | ConvertTo-Json -Depth 9 | Set-Content $list -Encoding utf8NoBOM; Start-Process (Join-Path $dir $exe) '--apart --wallpaper' -PassThru }
function Stop-Duskgrass($p) { Start-Process (Join-Path $dir $exe) '--apart --quit'; Start-Sleep 4; if (-not $p.HasExited) { 'Had to be stopped by id'; Stop-Process -Id $p.Id -Force; Start-Sleep 2 } }
$p = $null
try {
  $p = Start-Duskgrass $true; Start-Sleep 9
  $f = [Windows.Forms.Form]@{ Text = 'Duskgrass key test'; Width = 500; Height = 300; StartPosition = 'CenterScreen'; KeyPreview = $true }
  $f.add_KeyDown({ param($s, $e) $script:raw += '{0:X}' -f [int]$e.KeyData; if (@(16, 17, 18, 232) -notcontains $e.KeyValue) { $script:got += "$($e.KeyData)" }; $e.SuppressKeyPress = $true })
  $f.Show(); $f.Activate(); [K]::Take($f.Handle); Pause2 1200
  if ([K]::GetForegroundWindow() -ne $f.Handle) { throw 'My window could not come to the front, nothing was tried' }
  $script:got = @(); $script:raw = @(); Tap 0x12,0x44; Check 'Alt+D arrives as Ctrl+G, and as nothing else' (($script:got -join ',') -eq 'G, Control')
  Tap 0x7C; Check 'F13 arrives as two chords' (($script:got -join ',') -eq 'K, Control,J, Control')
  Tap 0x44; Check 'no key is stuck: D is only D' (($script:got -join ',') -eq 'D')
  Tap 0x12,0x45; Check 'a key outside the list reaches the app itself' (($script:got -join ',') -eq 'E, Alt')
  $f.FormBorderStyle = 'None'; $f.Bounds = [Windows.Forms.Screen]::PrimaryScreen.Bounds; $f.Hide(); $f.Show(); [K]::Take($f.Handle); Pause2 1500
  $script:got = @(); $script:raw = @(); Tap 0x12,0x44; Check 'full screen, as in a game: Duskgrass holds nothing' (($script:got -join ',') -eq 'D, Alt')
  $f.FormBorderStyle = 'Sizable'; $f.Size = '500,300'; Stop-Duskgrass $p; $p = Start-Duskgrass $false; Start-Sleep 9; $f.Hide(); $f.Show(); [K]::Take($f.Handle); Pause2 1200
  $script:got = @(); $script:raw = @(); Tap 0x12,0x44; Check 'switched off: Duskgrass holds nothing' (($script:got -join ',') -eq 'D, Alt')
} catch { $bad++; "$_" } finally { if ($f) { $f.Close() }; if ($p) { Stop-Duskgrass $p }; Remove-Item $list -EA 0 }
"KEYS FOR EACH APP PASSED: $($bad -eq 0)"
