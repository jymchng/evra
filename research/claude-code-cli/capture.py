"""Capture the public CLI grammar without invoking a command's action."""
import json
import re
import subprocess


def capture(path):
    help_text = subprocess.check_output(["claude", *path, "--help"], text=True)
    sections = {"Options:": [], "Commands:": []}
    section = None
    for line in help_text.splitlines():
        if line and not line.startswith(" "):
            section = sections.get(line)
        elif section is not None and re.match(r"^  \S", line):
            section.append(re.split(r"\s{2,}", line.strip(), maxsplit=1)[0])
    cli[" ".join(path) or "(root)"] = {
        "usage": help_text.splitlines()[0],
        "options": sections["Options:"],
        "commands": sections["Commands:"],
    }
    for entry in sections["Commands:"]:
        child = entry.split()[0].split("|")[0]
        if child != "help":
            capture([*path, child])


cli = {}
version = subprocess.check_output(["claude", "--version"], text=True).strip()
capture([])
print(json.dumps({"version": version, "cli": cli}, indent=2))
