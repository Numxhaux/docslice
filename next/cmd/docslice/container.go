package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
)

// With DOCSLICE_IMAGE set, a command runs inside a container of that image, with no network. The folders the command
// reads and writes are mounted at the paths they have outside, so every path means the same thing on both sides:
// the file's folder (read only), the work folder, the cache and the current folder.

const (
	imageSaid   = "DOCSLICE_IMAGE"
	programSaid = "DOCSLICE_CONTAINER" // docker by default; podman takes the same arguments
)

func realPath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return abs
}

func folderOf(file string) string {
	abs, err := filepath.Abs(file)
	if err != nil {
		return filepath.Dir(file)
	}
	return filepath.Dir(abs)
}

// inContainer runs the command line inside the image and returns what it exited with.
func inContainer(argv []string, a args) int {
	here, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	here = realPath(here)
	const readOnly, readWrite = "ro", "rw"
	mounts := map[string]string{here: readWrite}
	mount := func(folder, mode string) {
		if folder = realPath(folder); mounts[folder] != readWrite {
			mounts[folder] = mode
		}
	}
	if file := a.said["file"]; file != "" {
		mount(folderOf(file), readOnly)
	}
	if work := a.said["work"]; work != "" {
		if err := os.MkdirAll(work, 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		mount(work, readWrite)
	}
	replies := a.said["from"]
	if replies != "" && replies != "-" {
		mount(folderOf(replies), readOnly)
	}
	cache := os.Getenv("DOCSLICE_CACHE")
	if cache == "" {
		cache = filepath.Join(".docslice", "cache")
	}
	if abs, err := filepath.Abs(cache); err == nil {
		cache = abs
	}
	if err := os.MkdirAll(cache, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	mount(cache, readWrite)
	program := os.Getenv(programSaid)
	if program == "" {
		program = "docker"
	}
	command := []string{"run", "--rm", "--network", "none", "-w", here, "-e", "DOCSLICE_CACHE=" + cache, "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())}
	if replies == "-" {
		command = append(command, "-i")
	}
	if drawer := os.Getenv("DOCSLICE_DRAW"); drawer != "" {
		command = append(command, "-e", "DOCSLICE_DRAW="+drawer)
	}
	folders := make([]string, 0, len(mounts))
	for folder := range mounts {
		folders = append(folders, folder)
	}
	sort.Strings(folders)
	for _, folder := range folders {
		command = append(command, "-v", folder+":"+folder+":"+mounts[folder])
	}
	run := exec.Command(program, append(append(command, os.Getenv(imageSaid)), argv...)...)
	run.Stdin, run.Stdout, run.Stderr = os.Stdin, os.Stdout, os.Stderr
	err = run.Run()
	var exited *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exited):
		return exited.ExitCode()
	case errors.Is(err, exec.ErrNotFound):
		fmt.Fprintf(os.Stderr, "%s was not found; it is needed because %s is set\n", program, imageSaid)
		return 127
	}
	fmt.Fprintln(os.Stderr, err)
	return 1
}
