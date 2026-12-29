#!/usr/bin/env python3
"""The page of a release on GitHub: links to the files first, then the whole
list of changes in English; the technical part and the Russian text are folded.

    scripts/release_body.py v2.5.5 docs/release_notes/2-5-5.md [--prerelease]

Nothing of the notes is cut. The support bot makes its post from this page
(lxbox-support-bot, src/releases.ts): under a heading `English` or `Русский` it
takes the bold beginnings of items, 12 to 160 signs, five at most: the first one
of every section with a heading up to h4, then the others in order.
"""
import re
import sys

REPO = "https://github.com/Leadaxe/singbox-launcher"


def section(notes, name):
    m = re.search(r"^## %s[ \t]*\n(.*?)(?=^## |\Z)" % name, notes, re.S | re.M)
    return m.group(1).strip() if m else ""


def folded(title, text):
    return "<details>\n<summary><b>%s</b></summary>\n\n%s\n\n</details>\n" % (title, text)


def body(version, notes, prerelease=False):
    files = "%s/releases/download/%s" % (REPO, version)

    def link(name, text):
        return "[%s](%s/singbox-launcher-%s-%s)" % (text, files, version, name)

    en, ru = section(notes, "EN"), section(notes, "RU")
    if not en or not ru:
        sys.exit("release_body: the notes need both ## EN and ## RU")
    parts = re.split(r"^(?=### Technical)", en, maxsplit=1, flags=re.M)
    out = []
    if prerelease:
        out.append("> :warning: **Pre-release build**, for testing only. If you are not sure, take the "
                   "[latest stable release](%s/releases/latest).\n" % REPO)
    out += [
        "## Download\n",
        "| System | File |\n|---|---|",
        "| **Windows 10, 11** | **%s** · %s · %s |" % (
            link("win64-setup.exe", "Installer"),
            link("win64-full.zip", "portable, everything inside"),
            link("win64.zip", "portable, downloads the core itself")),
        "| **macOS** 13 and newer; Intel from 12 | **%s** |" % link("macos.zip", "Apple Silicon and Intel"),
        "| **macOS** 10.13–11, Intel | %s |" % link("macos-catalina.zip", "Intel"),
        "| **Windows 7** | %s |" % link("win7-32.zip", "x86 and x64"),
        "| **Linux** | [build from source](%s/blob/%s/docs/BUILD_LINUX.md) |" % (REPO, version),
        "\n[How to install](%s/blob/%s/README.md#installation) · [checksums](%s/checksums.txt)\n" % (REPO, version, files),
    ]
    out.append("## 🇬🇧 English\n\n%s\n" % parts[0].strip())
    if len(parts) > 1:
        out.append(folded("Technical / Internal", parts[1].strip()))
    out.append(folded("На русском", "## 🇷🇺 Русский\n\n" + ru))
    return "\n".join(out)


if __name__ == "__main__":
    args = [a for a in sys.argv[1:] if a != "--prerelease"]
    if len(args) != 2:
        sys.exit(__doc__)
    with open(args[1], encoding="utf-8") as f:
        sys.stdout.write(body(args[0], f.read(), "--prerelease" in sys.argv))
