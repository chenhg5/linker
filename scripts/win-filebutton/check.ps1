# Waits for drive.cjs's second click, then lists visible top-level windows
# (an Open dialog is class #32770) and screenshots the desktop.
param([string]$Out = "shots")
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
Add-Type @"
using System; using System.Text; using System.Runtime.InteropServices; using System.Collections.Generic;
public static class W {
  public delegate bool P(IntPtr h, IntPtr l);
  [DllImport("user32.dll")] public static extern bool EnumWindows(P f, IntPtr l);
  [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
  [DllImport("user32.dll")] public static extern int GetClassName(IntPtr h, StringBuilder s, int n);
  [DllImport("user32.dll")] public static extern int GetWindowText(IntPtr h, StringBuilder s, int n);
  [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr h, out uint pid);
  public static List<string> List() {
    var o = new List<string>();
    EnumWindows((h, l) => { if (IsWindowVisible(h)) { var c = new StringBuilder(256); var t = new StringBuilder(256); uint pid; GetClassName(h, c, 256); GetWindowText(h, t, 256); GetWindowThreadProcessId(h, out pid); o.Add(pid + "`t" + c + "`t" + t); } return true; }, IntPtr.Zero);
    return o;
  }
}
"@
function Shot($name) {
  $b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
  $bmp = New-Object System.Drawing.Bitmap $b.Width, $b.Height
  $g = [System.Drawing.Graphics]::FromImage($bmp)
  $g.CopyFromScreen($b.Location, [System.Drawing.Point]::Empty, $b.Size)
  $bmp.Save((Join-Path $Out $name)); $g.Dispose(); $bmp.Dispose()
}
for ($i = 0; $i -lt 180 -and -not (Test-Path clicked); $i++) { Start-Sleep -Seconds 1 }
if (-not (Test-Path clicked)) { "drive.cjs never clicked"; Shot "desktop-noclick.png"; exit 1 }
Start-Sleep -Seconds 4
$procs = Get-Process | Where-Object { $_.ProcessName -like "Linker*" -or $_.ProcessName -like "msedgewebview2*" } | ForEach-Object { $_.Id }
"Linker and WebView2 pids: $($procs -join ',')"
$wins = [W]::List()
$wins | Where-Object { $_ -match "#32770|Linker|Open|打开" } | ForEach-Object { "window: $_" }
$dialog = $wins | Where-Object { $_ -match "`t#32770`t" }
"native Open dialog present: $([bool]$dialog)"
Shot "3-desktop-after-click.png"
