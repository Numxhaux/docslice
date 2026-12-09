"""Who draws a page. The rest of the package asks a drawer for two things and does not care which one answers.

  picture(path, number)     -> image.Canvas of the whole page
  text_lines(path, number)  -> [[x, y, w, h, text]]: where each line of text is drawn, in CSS pixels

A new drawer is one more entry in DRAWERS.
"""
import os

from .libreoffice import LibreOffice
from .own import Own

DRAWERS = {"libreoffice": LibreOffice, "own": Own}
BY_FORMAT = {".xlsx": "own", ".xlsm": "own"}  # LibreOffice's pages of a sheet do not map to the sheet's cells


def drawer(name=None, path=""):
    name = name or os.environ.get("DOCSLICE_DRAW") or BY_FORMAT.get(os.path.splitext(path)[1].lower(), "libreoffice")
    if name not in DRAWERS:
        raise SystemExit(f"unknown drawer {name!r}; one of: {', '.join(DRAWERS)}")
    return DRAWERS[name]()
