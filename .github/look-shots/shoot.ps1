param([string]$Exe, [string]$Out, [string]$Pre)
$ErrorActionPreference = "Continue"
Add-Type -AssemblyName System.Drawing, System.Windows.Forms
Add-Type @"
using System; using System.Text; using System.Collections.Generic; using System.Runtime.InteropServices;
public class W {
  public delegate bool E(IntPtr h, IntPtr l);
  [StructLayout(LayoutKind.Sequential)] public struct R { public int L, T, Rt, B; }
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h);
  [DllImport("user32.dll")] public static extern bool MoveWindow(IntPtr h, int x, int y, int w, int ht, bool r);
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out R r);
  [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
  [DllImport("user32.dll")] public static extern bool EnumWindows(E e, IntPtr l);
  [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr h, out uint p);
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern int GetWindowText(IntPtr h, StringBuilder s, int n);
  [DllImport("user32.dll")] public static extern bool SetWindowPos(IntPtr h, IntPtr a, int x, int y, int w, int ht, uint f);
  public static List<IntPtr> Of(uint pid) {
    var l = new List<IntPtr>();
    EnumWindows((h, x) => { uint p; GetWindowThreadProcessId(h, out p); if (p == pid && IsWindowVisible(h)) l.Add(h); return true; }, IntPtr.Zero);
    return l;
  }
  public static string Title(IntPtr h) { var s = new StringBuilder(200); GetWindowText(h, s, 200); return s.ToString(); }
}
"@
[W]::SetProcessDPIAware() | Out-Null
New-Item -ItemType Directory -Force $Out | Out-Null
$addr = "http://127.0.0.1:39263"
$env:IDLE_CHECK_ADDR = "127.0.0.1:39263"
function Ask($p) { try { (Invoke-WebRequest "$addr$p" -UseBasicParsing -TimeoutSec 60).Content } catch { "ASK $p $_" } }
function Screen($n) {
  $b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
  $i = New-Object System.Drawing.Bitmap $b.Width, $b.Height
  $g = [System.Drawing.Graphics]::FromImage($i)
  $g.CopyFromScreen(0, 0, 0, 0, $i.Size); $i.Save("$Out\$Pre-$n.png"); $g.Dispose(); $i.Dispose()
}
# a picture of the only window whose title has the text
function Shot($h, $n) {
  [W]::SetWindowPos($h, [IntPtr](-1), 0, 0, 0, 0, 0x41) | Out-Null
  [W]::SetForegroundWindow($h) | Out-Null
  Start-Sleep -Milliseconds 1200
  $r = New-Object W+R; [W]::GetWindowRect($h, [ref]$r) | Out-Null
  $w = [Math]::Max(1, $r.Rt - $r.L); $ht = [Math]::Max(1, $r.B - $r.T)
  $i = New-Object System.Drawing.Bitmap $w, $ht
  $g = [System.Drawing.Graphics]::FromImage($i)
  $g.CopyFromScreen($r.L, $r.T, 0, 0, $i.Size); $i.Save("$Out\$Pre-$n.png"); $g.Dispose(); $i.Dispose()
  [W]::SetWindowPos($h, [IntPtr](-2), 0, 0, 0, 0, 0x43) | Out-Null
}
Start-Process $Exe -WorkingDirectory (Split-Path $Exe)
$main = $null
foreach ($k in 1..90) {
  Start-Sleep 1
  foreach ($x in Get-Process singbox-launcher* -ErrorAction SilentlyContinue) {
    foreach ($h in [W]::Of($x.Id)) {
      $t = [W]::Title($h)
      if ($t -like "*OpenGL*") { "$k asks: $t"; [W]::SetForegroundWindow($h) | Out-Null; Start-Sleep 1; [System.Windows.Forms.SendKeys]::SendWait("{ENTER}"); Start-Sleep 3 }
      elseif ($t -like "*Launcher*") { $main = $h; $p = $x }
    }
  }
  if ($main) { "$k window of $($p.Id)"; break }
}
if (-not $main) { "NO WINDOW"; Screen "screen"; Get-Process singbox-launcher* -ErrorAction SilentlyContinue | ForEach-Object { Stop-Process -Id $_.Id -Force }; exit }
Start-Sleep 14
$l = [W]::Of($p.Id); $l | ForEach-Object { "window $_ '$([W]::Title($_))'" }
Ask "/open?i=0" | Out-Null
"$(Ask '/zz?window=0')"
foreach ($i in 0..5) { Ask "/open?i=$i" | Out-Null; Start-Sleep 1
  $main = [W]::Of($p.Id) | Where-Object { [W]::Title($_) -like "*Launcher*" } | Select-Object -First 1
  Shot $main "main-$i" }
Ask "/open?i=0" | Out-Null
$r = New-Object W+R; [W]::GetWindowRect($main, [ref]$r) | Out-Null
[W]::MoveWindow($main, 0, 0, 300, $r.B - $r.T, $true) | Out-Null; Start-Sleep 1
Shot $main "narrow-main"
[W]::MoveWindow($main, 0, 0, $r.Rt - $r.L, $r.B - $r.T, $true) | Out-Null
$had = [W]::Of($p.Id)
"$(Ask '/zz?open=wizard')"; Start-Sleep 6
$wiz = [W]::Of($p.Id) | Where-Object { $had -notcontains $_ } | Select-Object -First 1
if ($wiz) {
  foreach ($i in 0..6) { "$(Ask "/zz?window=last&tab=$i")"; Start-Sleep 2; Shot $wiz "wizard-$i" }
  [W]::MoveWindow($wiz, 0, 0, 300, 700, $true) | Out-Null; Start-Sleep 1
  foreach ($i in 0, 2, 4) { Ask "/zz?window=last&tab=$i" | Out-Null; Start-Sleep 2; Shot $wiz "narrow-wizard-$i" }
} else { "no wizard" }
$had = [W]::Of($p.Id)
"$(Ask '/zz?open=chat')"; Start-Sleep 4
$chat = [W]::Of($p.Id) | Where-Object { $had -notcontains $_ } | Select-Object -First 1
if ($chat) { Shot $chat "chat" } else { "no chat" }
Screen "screen"
$left = Get-Process -Id $p.Id -ErrorAction SilentlyContinue
if (-not $left) { "THE LAUNCHER HAS EXITED" }
Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue
