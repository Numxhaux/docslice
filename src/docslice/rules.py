"""The user's standing rules: DOCSLICE.md, in the folder the command runs in or the nearest one above it."""
import os

NAME = "DOCSLICE.md"


def find(start):
    """The path of the nearest DOCSLICE.md at or above start, or None."""
    folder = os.path.abspath(start)
    while True:
        path = os.path.join(folder, NAME)
        if os.path.isfile(path):
            return path
        above = os.path.dirname(folder)
        if above == folder:
            return None
        folder = above


def said(start):
    """What `docslice rules` prints: the file's path and its text, or that there is none."""
    path = find(start)
    if not path:
        return "no rules"
    with open(path, encoding="utf-8") as f:
        text = f.read().strip()
    return f"rules {path}\n{text}" if text else "no rules"
