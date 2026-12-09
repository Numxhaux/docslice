"""Format readers. A reader gives the number of pages and each page's materials; nothing else in the package opens the file's XML."""
import os

from . import pptx, xlsx

READERS = {".pptx": pptx, ".xlsx": xlsx, ".xlsm": xlsx}


def reader(path):
    ext = os.path.splitext(path)[1].lower()
    if ext not in READERS:
        raise SystemExit(f"no reader for {ext or path!r}; one of: {', '.join(READERS)}")
    return READERS[ext]
