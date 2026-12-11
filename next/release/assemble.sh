#!/bin/sh
# Assembles what a release carries, from the repository's root:
#
#   next/release/assemble.sh OUT
#
# OUT/plugin is the plugin as the release branch holds it: the skills, the agents, the manifest, bin/docslice and a
# docslice for each system under libexec. OUT/assets is what the GitHub Release carries: the same programs and their
# checksums.
set -eu
out=$1
root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
systems="darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64"
called='python3 -I "${CLAUDE_PLUGIN_ROOT}/bin/docslice"'
calls='"${CLAUDE_PLUGIN_ROOT}/bin/docslice"'

rm -rf "$out"
mkdir -p "$out/plugin/bin" "$out/plugin/libexec" "$out/plugin/.claude-plugin" "$out/assets"
for system in $systems; do
    os=${system%/*} arch=${system#*/}
    name=docslice-$os-$arch
    [ "$os" = windows ] && name=$name.exe
    (cd "$root/next" && GOOS=$os GOARCH=$arch CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o "$out/plugin/libexec/$name" ./cmd/docslice)
    cp "$out/plugin/libexec/$name" "$out/assets/$name"
done
(cd "$out/assets" && shasum -a 256 docslice-* > checksums.txt)

cp "$root/next/release/docslice" "$out/plugin/bin/docslice"
chmod +x "$out/plugin/bin/docslice"
cp "$root/.claude-plugin/plugin.json" "$out/plugin/.claude-plugin/plugin.json"
cp "$root/LICENSE" "$root/README.md" "$out/plugin/"
cp -R "$root/skills" "$root/agents" "$out/plugin/"
# the skills call the program by its place in the plugin, not the Python one
grep -rlF "$called" "$out/plugin/skills" "$out/plugin/agents" | while read -r file; do
    sed "s|$called|$calls|g" "$file" > "$file.new" && mv "$file.new" "$file"
done
if grep -rn 'python3' "$out/plugin/skills" "$out/plugin/agents"; then
    echo "assemble: the plugin still calls python3" >&2
    exit 1
fi
