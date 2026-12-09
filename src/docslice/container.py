"""Run a command inside the image $DOCSLICE_IMAGE names, with no network.

The folders the command reads and writes are mounted at the paths they have outside, so every path means the same thing on both sides:
the file's folder (read only), the work folder, the cache and the current folder.
"""
import os
import subprocess
import sys

PROGRAM = "DOCSLICE_CONTAINER"  # docker by default; podman takes the same arguments


def run(argv, args):
    image = os.environ["DOCSLICE_IMAGE"]
    here = os.path.realpath(os.getcwd())
    mounts = {here: "rw"}

    def mount(folder, mode):
        folder = os.path.realpath(folder)
        if mounts.get(folder) != "rw":
            mounts[folder] = mode

    if getattr(args, "file", None):
        mount(os.path.dirname(os.path.abspath(args.file)), "ro")
    if getattr(args, "work", None):
        os.makedirs(args.work, exist_ok=True)
        mount(args.work, "rw")
    replies = getattr(args, "replies", None)
    if replies and replies != "-":
        mount(os.path.dirname(os.path.abspath(replies)), "ro")
    cache = os.path.abspath(os.environ.get("DOCSLICE_CACHE") or os.path.join(".docslice", "cache"))
    os.makedirs(cache, exist_ok=True)
    mount(cache, "rw")
    command = [os.environ.get(PROGRAM, "docker"), "run", "--rm", "--network", "none", "-w", here, "-e", f"DOCSLICE_CACHE={cache}"]
    if hasattr(os, "getuid"):
        command += ["--user", f"{os.getuid()}:{os.getgid()}"]
    if replies == "-":
        command.append("-i")
    if os.environ.get("DOCSLICE_DRAW"):
        command += ["-e", f"DOCSLICE_DRAW={os.environ['DOCSLICE_DRAW']}"]
    for folder, mode in sorted(mounts.items()):
        command += ["-v", f"{folder}:{folder}:{mode}"]
    try:
        return subprocess.run(command + [image] + list(argv)).returncode
    except FileNotFoundError:
        print(f"{command[0]} was not found; it is needed because DOCSLICE_IMAGE is set", file=sys.stderr)
        return 127
