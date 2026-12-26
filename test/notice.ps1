# A small note at the top of the screen while a test has Duskgrass closed. It never takes the front and lets clicks through. Closes by itself.
param([string]$Text, [int]$Seconds = 480)
Add-Type -ReferencedAssemblies System.Windows.Forms, System.Drawing, System.Drawing.Primitives, System.Windows.Forms.Primitives, System.ComponentModel.Primitives @'
public class Notice : System.Windows.Forms.Form {
  protected override bool ShowWithoutActivation { get { return true; } }
  protected override System.Windows.Forms.CreateParams CreateParams { get { var c = base.CreateParams; c.ExStyle |= 0x08000000 | 0x80 | 0x20 | 0x80000 | 8; return c; } }
}
'@
$f = [Notice]::new(); $f.FormBorderStyle = 'None'; $f.StartPosition = 'Manual'; $f.BackColor = '#130103'; $f.ForeColor = '#FFE0D6'; $f.Opacity = .96; $f.Font = [Drawing.Font]::new('Segoe UI', 13)
$l = [Windows.Forms.Label]::new(); $l.Text = $Text; $l.Dock = 'Fill'; $l.TextAlign = 'MiddleCenter'; $f.Controls.Add($l)
$w = [Windows.Forms.Screen]::PrimaryScreen.Bounds.Width; $f.Size = [Drawing.Size]::new(760, 64); $f.Location = [Drawing.Point]::new(($w - 760) / 2, 24)
$t = [Windows.Forms.Timer]::new(); $t.Interval = $Seconds * 1000; $t.Add_Tick({ $f.Close() }); $t.Start(); [Windows.Forms.Application]::Run($f)
