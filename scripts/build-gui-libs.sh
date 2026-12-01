#!/usr/bin/env bash
# Build the cimgui and GLFW static libraries giu needs on linux/arm64.
# linux/amd64 uses the prebuilt libraries shipped inside cimgui-go.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
ver=$(awk '/^github.com\/AllenDang\/cimgui-go / { print $2; exit }' "$root/go.sum")
if [[ -z "$ver" ]]; then
	echo "cimgui-go is not in go.sum; run go mod download first" >&2
	exit 1
fi

src="$(go env GOMODCACHE)/github.com/!allen!dang/cimgui-go@${ver}"
if [[ ! -d "$src" ]]; then
	(cd "$root" && go mod download "github.com/AllenDang/cimgui-go@${ver}")
fi

out="$root/third_party/gui"
mkdir -p "$out"

cmake -S "$src/thirdparty/glfw" -B /tmp/stressnet-glfw \
	-D GLFW_BUILD_DOCS=OFF \
	-D GLFW_BUILD_TESTS=OFF \
	-D GLFW_BUILD_EXAMPLES=OFF \
	-D GLFW_BUILD_WAYLAND=OFF
cmake --build /tmp/stressnet-glfw -j"$(nproc)"
cp -f /tmp/stressnet-glfw/src/libglfw3.a "$out/libglfw3.a"

cmake -S "$src/lib" -B /tmp/stressnet-cimgui
cmake --build /tmp/stressnet-cimgui -j"$(nproc)"
cp -f /tmp/stressnet-cimgui/cimgui.a "$out/cimgui.a"

echo "Wrote $out/cimgui.a and $out/libglfw3.a"
