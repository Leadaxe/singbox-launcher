param([string]$Exe, [string]$Out)
Add-Type -AssemblyName System.Drawing, System.Windows.Forms
Add-Type @"
using System; using System.Runtime.InteropServices;
public class W {
  [StructLayout(LayoutKind.Sequential)] public struct P { public int X, Y; }
  [StructLayout(LayoutKind.Sequential)] public struct R { public int L, T, Rt, B; }
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h);
  [DllImport("user32.dll")] public static extern bool MoveWindow(IntPtr h, int x, int y, int w, int ht, bool r);
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out R r);
  [DllImport("user32.dll")] public static extern bool ClientToScreen(IntPtr h, ref P p);
  [DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
  [DllImport("user32.dll")] public static extern void mouse_event(uint f, int x, int y, uint d, UIntPtr e);
}
"@
[W]::SetProcessDPIAware() | Out-Null
New-Item -ItemType Directory -Force $Out | Out-Null
function Shot($n) {
  $b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
  $i = New-Object System.Drawing.Bitmap $b.Width, $b.Height
  $g = [System.Drawing.Graphics]::FromImage($i)
  $g.CopyFromScreen(0, 0, 0, 0, $i.Size); $i.Save("$Out\$n.png"); $g.Dispose(); $i.Dispose()
}
function Main {
  Get-Process singbox-launcher -ErrorAction SilentlyContinue |
    Where-Object { $_.MainWindowHandle -ne 0 } | Select-Object -First 1
}
function Click($h, $x, $y) {
  $c = New-Object W+P; $c.X = $x; $c.Y = $y
  [W]::ClientToScreen($h, [ref]$c) | Out-Null
  [W]::SetCursorPos($c.X, $c.Y) | Out-Null; Start-Sleep -Milliseconds 400
  [W]::mouse_event(2, 0, 0, 0, [UIntPtr]::Zero); Start-Sleep -Milliseconds 80
  [W]::mouse_event(4, 0, 0, 0, [UIntPtr]::Zero)
}
Start-Process $Exe -WorkingDirectory (Split-Path $Exe)
$h = [IntPtr]::Zero
foreach ($k in 1..90) {
  Start-Sleep 1
  $m = Main
  if (-not $m) { continue }
  "$k '$($m.MainWindowTitle)'"
  if ($m.MainWindowTitle -like "*OpenGL*") {
    [W]::SetForegroundWindow($m.MainWindowHandle) | Out-Null; Start-Sleep 1
    [System.Windows.Forms.SendKeys]::SendWait("{ENTER}"); Start-Sleep 3
    Shot "ask-$k"; continue
  }
  $h = $m.MainWindowHandle; break
}
Start-Sleep 12
Shot "start"
if ($h -ne 0) {
  $h = (Main).MainWindowHandle
  $r = New-Object W+R; [W]::GetWindowRect($h, [ref]$r) | Out-Null
  "window $($r.L) $($r.T) $($r.Rt) $($r.B)"
  [W]::MoveWindow($h, 0, 0, $r.Rt - $r.L, $r.B - $r.T, $true) | Out-Null
  [W]::SetForegroundWindow($h) | Out-Null
  Start-Sleep 3
  $n = 0
  foreach ($x in 60, 182, 317, 450, 652, 60) { Click $h $x 21; Start-Sleep 3; Shot "tab-$n"; $n++ }
}
Get-Process singbox-launcher -ErrorAction SilentlyContinue | Stop-Process -Force
