#!/bin/sh
# docker run --rm -v "$PWD":/caution -w /caution caution-linux sh internal/terminal/platform/wayland/gen.sh
set -eu
cd "$(dirname "$0")"
W=/usr/share/wayland/wayland.xml
P=/usr/share/wayland-protocols
# doc comments go, the license comment stays
strip() { awk '/^[ \t]*\/\*\*/{doc=n++>0} !doc{print} doc&&/\*\//{doc=0}' | cat -s; }
gen() {
	wayland-scanner client-header "$2" /dev/stdout | strip > "$1.h"
	wayland-scanner private-code "$2" /dev/stdout | strip > "$1.c"
}
gen wayland $W
gen xdg-shell $P/stable/xdg-shell/xdg-shell.xml
gen viewporter $P/stable/viewporter/viewporter.xml
gen xdg-decoration $P/unstable/xdg-decoration/xdg-decoration-unstable-v1.xml
gen fractional-scale $P/staging/fractional-scale/fractional-scale-v1.xml
gen cursor-shape $P/staging/cursor-shape/cursor-shape-v1.xml
gen text-input $P/unstable/text-input/text-input-unstable-v3.xml
wayland-scanner private-code $P/stable/tablet/tablet-v2.xml /dev/stdout | strip > tablet.c
