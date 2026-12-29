#!/usr/bin/env python3
"""The page of a release on GitHub: links to the files first, then the main
changes in English, everything else folded.

    scripts/release_body.py v2.5.5 docs/release_notes/2-5-5.md [--prerelease]

The notes have `## EN` and `## RU`. What stands in `## EN` before its first `###`
is seen at once, the rest of it and the whole of `## RU` are under <details>.

The support bot makes its post from this page (lxbox-support-bot, src/releases.ts):
under a heading `English` or `Русский` it takes the bold beginnings of the first
five items, 12 to 160 signs each. So the lines before the first `###` begin with a
bold sentence, and the headings of the folded part are small (h5): the bot takes
one item from every section it sees.
"""
import re
import sys

REPO = "https://github.com/Leadaxe/singbox-launcher"


def section(notes, name):
    m = re.search(r"^## %s[ \t]*\n(.*?)(?=^## |\Z)" % name, notes, re.S | re.M)
    return m.group(1).strip() if m else ""


def folded(title, text):
    return "<details>\n<summary><b>%s</b></summary>\n\n%s\n\n</details>\n" % (title, text)


def small(text):
    return re.sub(r"^###(?= )", "#####", text, flags=re.M)


def body(version, notes, prerelease=False):
    files = "%s/releases/download/%s" % (REPO, version)

    def link(name, text):
        return "[%s](%s/singbox-launcher-%s-%s)" % (text, files, version, name)

    en, ru = section(notes, "EN"), section(notes, "RU")
    if not en or not ru:
        sys.exit("release_body: the notes need both ## EN and ## RU")
    parts = re.split(r"^(?=### )", en, maxsplit=1, flags=re.M)
    main, rest = parts[0].strip(), parts[1].strip() if len(parts) > 1 else ""
    if not main and not prerelease:
        sys.exit("release_body: write the main changes in ## EN before the first ###")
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
    if main:
        out.append("## 🇬🇧 English\n\n### What is new\n\n%s\n" % main)
    if rest:
        out.append(folded("All changes", small(rest)))
    out.append(folded("На русском", "## 🇷🇺 Русский\n\n### Что нового\n\n" + small(ru)))
    return "\n".join(out)


if __name__ == "__main__":
    args = [a for a in sys.argv[1:] if a != "--prerelease"]
    if len(args) != 2:
        sys.exit(__doc__)
    with open(args[1], encoding="utf-8") as f:
        sys.stdout.write(body(args[0], f.read(), "--prerelease" in sys.argv))
