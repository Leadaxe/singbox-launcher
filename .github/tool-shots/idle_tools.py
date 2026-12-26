"""The window of the tools is open and nobody touches it: how many redraws in 20 s."""
import os, sys, tempfile, time, subprocess
sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "..", "build"))
import check_idle_redraws as c

binary = os.path.abspath(sys.argv[1])
c.watch_frames(binary)
machine = subprocess.Popen([sys.argv[2], c.MACHINE])
launcher = c.start(binary, tempfile.mkdtemp())
bad = 0
try:
    c.wait_sections(launcher)
    time.sleep(25)
    for where in ("", "&machine=1"):
        if where:
            c.debug_api("/remote/machines/box/ui/connect")
            time.sleep(8)
        for i in range(9):
            c.ask("/open?i=0")
            before = c.frames()
            name = c.ask("/tool?i=%d%s" % (i, where)).decode()
            time.sleep(1)
            opened = c.frames() - before
            n = c.measure(16, 20)
            print("%-18s %-9s %d redraws in 20 s, %d when opened" % (name, "machine" if where else "computer", n, opened), flush=True)
            bad += n > 0 or opened == 0
finally:
    launcher.kill(); launcher.wait(); machine.kill(); machine.wait(); c.stop_watching()
sys.exit(1 if bad else 0)
