#!/usr/bin/env python3
"""Nobody touches the launcher: how many times does it redraw its windows?

Fyne redraws a whole window on any Refresh, so a timer that calls Refresh without
a change costs the processor all the time. The check opens every section of the
main window, leaves it alone and counts the frames. More than --max: exit 1 with the
names of the sections; exit 2 — the check itself has not worked.

Linux with sudo (the frames are counted by a uprobe on glfwSwapBuffers) and a
display, for example under xvfb-run:

    go build -tags idlecheck -o /tmp/launcher .
    xvfb-run -a python3 build/check_idle_redraws.py /tmp/launcher

The data folder is a new temporary one: no core, no VPN, no servers.
To see who redraws, while the launcher runs:

    sudo bpftrace -e 'uprobe:/tmp/launcher:"fyne.io/fyne/v2/internal/driver/common.(*Canvas).Refresh"
        { @[ustack(perf, 16)] = count(); }'
"""
import argparse
import json
import os
import re
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request

ADDR = "127.0.0.1:39263"
TRACING = "/sys/kernel/tracing"
EVENT = "idle_redraws/swap"


def broken(why):
    """The check itself has not worked: 2, while 1 is only for the redraws."""
    print("The check has not worked: " + why, file=sys.stderr)
    sys.exit(2)


def sudo(script):
    return subprocess.run(["sudo", "sh", "-c", script], check=True, capture_output=True, text=True).stdout


def file_offset(binary, symbol):
    """Where the code of the symbol lies in the file: uprobes are set by it."""
    symbols = subprocess.run(["nm", binary], check=True, capture_output=True, text=True).stdout
    found = re.search(r"^([0-9a-f]+) [Tt] %s$" % symbol, symbols, re.M)
    if not found:
        broken("%s is not in %s: build it without -s" % (symbol, binary))
    address = int(found.group(1), 16)
    segments = subprocess.run(["readelf", "-lW", binary], check=True, capture_output=True, text=True).stdout
    for m in re.finditer(r"^\s+LOAD\s+(0x\w+)\s+(0x\w+)\s+0x\w+\s+(0x\w+)", segments, re.M):
        offset, start, size = (int(x, 16) for x in m.groups())
        if start <= address < start + size:
            return offset + address - start
    broken("%s is outside the segments of %s" % (symbol, binary))


def watch_frames(binary):
    stop_watching()
    sudo("echo 'p:%s %s:%#x' >> %s/uprobe_events && echo 1 > %s/events/%s/enable"
         % (EVENT, binary, file_offset(binary, "glfwSwapBuffers"), TRACING, TRACING, EVENT))


def stop_watching():
    sudo("cd %s; if [ -d events/%s ]; then echo 0 > events/%s/enable; echo '-:%s' >> uprobe_events; fi"
         % (TRACING, EVENT, EVENT, EVENT))


def frames():
    for line in sudo("cat %s/uprobe_profile" % TRACING).splitlines():
        fields = line.split()
        if fields[1] == EVENT.split("/")[1]:
            return int(fields[2])
    broken("the frame counter is not in uprobe_profile")


def ask(path):
    with urllib.request.urlopen("http://%s%s" % (ADDR, path), timeout=30) as answer:
        return answer.read()


def start(binary, data):
    os.makedirs(os.path.join(data, "bin"))
    settings = {"lang": "en", "first_run_notice_shown": True, "debug_api_enabled": True,
                "debug_api_token": "idle", "debug_api_port": 39264}
    with open(os.path.join(data, "bin", "settings.json"), "w") as f:
        json.dump(settings, f)
    env = dict(os.environ, IDLE_CHECK_ADDR=ADDR, SINGBOX_LAUNCHER_DATA_DIR=data,
               SINGBOX_LAUNCHER_LOG_DIR=os.path.join(data, "logs"), LIBGL_ALWAYS_SOFTWARE="1")
    return subprocess.Popen([binary], env=env)


def wait_sections(launcher):
    for _ in range(60):
        if launcher.poll() is not None:
            broken("the launcher has exited with %s" % launcher.returncode)
        try:
            names = json.loads(ask("/sections"))
            if len(names) > 1:
                return names
        except (urllib.error.URLError, OSError):
            pass
        time.sleep(1)
    broken("no sections in the main window: teach mainSections in idlecheck.go the new look of it")


def measure(settle, seconds):
    time.sleep(settle)
    before = frames()
    time.sleep(seconds)
    return frames() - before


def main():
    args = argparse.ArgumentParser()
    args.add_argument("binary")
    args.add_argument("--max", type=int, default=3, help="frames allowed in one section")
    args.add_argument("--seconds", type=int, default=20)
    args = args.parse_args()
    binary = os.path.abspath(args.binary)

    watch_frames(binary)
    launcher = start(binary, tempfile.mkdtemp(prefix="idle-redraws-"))
    failed = []
    try:
        names = wait_sections(launcher)
        time.sleep(25)  # the start: versions, the template, the first look for updates
        if frames() == 0:
            broken("not a single frame since the start: the counter does not see the window")
        for i, name in enumerate(names):
            ask("/open?i=%d" % i)
            count = measure(5, args.seconds)
            print("%-14s %4d redraws in %d s%s" % (name, count, args.seconds, "" if count <= args.max else "   <- too many"), flush=True)
            if count > args.max:
                failed.append(name)
        if launcher.poll() is not None:
            broken("the launcher has exited with %s" % launcher.returncode)
    finally:
        launcher.kill()
        launcher.wait()
        stop_watching()
    if failed:
        sys.exit("The window is redrawn while nothing happens: %s. A timer calls Refresh or SetText without a change." % ", ".join(failed))


if __name__ == "__main__":
    try:
        main()
    except Exception as e:
        broken(repr(e))
