# Tries the cover over sign-in and the coming back after a fault with a test copy, once the PC has been idle for 20 seconds. pwsh -File test\signin.ps1 Duskgrass-try.exe
param([string]$exe = 'Duskgrass.exe')
Add-Type @'
using System; using System.Text; using System.Runtime.InteropServices;
public static class G {
  [StructLayout(LayoutKind.Sequential)] public struct R { public int L, T, Rt, B; }
  [StructLayout(LayoutKind.Sequential)] public struct I { public uint Size, Time; }
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern IntPtr FindWindowEx(IntPtr p, IntPtr a, string c, string t);
  [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr h, out uint p);
  [DllImport("user32.dll")] static extern bool GetWindowRect(IntPtr h, out R r);
  [DllImport("user32.dll")] static extern int GetWindowLong(IntPtr h, int i);
  [DllImport("user32.dll")] static extern bool GetLastInputInfo(ref I i);
  [DllImport("user32.dll")] static extern IntPtr GetForegroundWindow();
  public static double Idle() { var i = new I(); i.Size = 8; GetLastInputInfo(ref i); return unchecked((uint)Environment.TickCount - i.Time) / 1000.0; }
  public static string Of(uint pid) { IntPtr h = IntPtr.Zero; while ((h = FindWindowEx(IntPtr.Zero, h, "FieldWindow", null)) != IntPtr.Zero) { uint p; GetWindowThreadProcessId(h, out p); if (p == pid) { R r; GetWindowRect(h, out r); return r.L + "," + r.T + "," + r.Rt + "," + r.B + ((GetWindowLong(h, -20) & 8) != 0 ? " topmost" : "") + (GetForegroundWindow() == h ? " in front" : ""); } } return "no window"; }
}
'@
Add-Type -AssemblyName System.Drawing
$dir = Split-Path $PSScriptRoot; $file = Join-Path $dir $exe; $name = [IO.Path]::GetFileNameWithoutExtension($exe); $until = (Get-Date).AddMinutes(8)
while ([G]::Idle() -lt 20) { if ((Get-Date) -gt $until) { 'The PC was in use the whole time, nothing was tried'; exit 3 }; Start-Sleep 2 }
function Pic($n) { $b = [Drawing.Bitmap]::new(1920, 1080); $g = [Drawing.Graphics]::FromImage($b); $g.CopyFromScreen(0, 0, 0, 0, $b.Size); $s = [Drawing.Bitmap]::new($b, 960, 540); $s.Save("$PSScriptRoot\signin-$n.jpg", [Drawing.Imaging.ImageFormat]::Jpeg); $g.Dispose() }
function Main { Get-CimInstance Win32_Process -Filter "Name='$exe'" | ? CommandLine -notmatch '--guard=' | select -First 1 }
$note = "$dir\data\breaksTest.txt"; if (Test-Path $note) { Set-Content $note '' }
$t = [Diagnostics.Stopwatch]::StartNew(); $p = Start-Process $file '--apart --revive --wallpaper --signin' -PassThru
while ([G]::Of($p.Id) -eq 'no window' -and $t.ElapsedMilliseconds -lt 9000) { Start-Sleep -m 10 }
"window after ms: $($t.ElapsedMilliseconds) | $([G]::Of($p.Id))"; Pic '1-first'
while ([G]::Of($p.Id) -match 'topmost' -and $t.ElapsedMilliseconds -lt 40000) { Start-Sleep -m 50 }
"cover gone after ms: $($t.ElapsedMilliseconds) | $([G]::Of($p.Id))"; Start-Sleep 2; Pic '2-settled'; "after 2 s: $([G]::Of($p.Id))"
$id = $p.Id
foreach ($n in 1..4) {
  Stop-Process -Id $id -Force; $t.Restart(); $m = $null; while (-not $m -and $t.ElapsedMilliseconds -lt 15000) { Start-Sleep -m 200; $m = Main }
  if ($m) { $id = $m.ProcessId; Start-Sleep 7; "broken $n times: came back after ms $($t.ElapsedMilliseconds - 7000), $([G]::Of($id))" } else { "broken $n times: did not come back"; break } }
if (Main) { Start-Process $file '--apart --quit'; Start-Sleep 4 }
"left behind: $(@(Get-Process $name -EA 0).Count) processes | own taskbar note $(Test-Path "$dir\data\taskbarTest.txt")"
