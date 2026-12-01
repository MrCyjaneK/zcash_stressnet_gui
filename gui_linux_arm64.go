//go:build linux && arm64

package main

// giu's cimgui-go module only ships a prebuilt cimgui/glfw for linux/amd64.
// On linux/arm64 these static libraries are produced by scripts/build-gui-libs.sh.

/*
#cgo LDFLAGS: ${SRCDIR}/third_party/gui/cimgui.a ${SRCDIR}/third_party/gui/libglfw3.a -ldl -lGL -lX11 -lXrandr -lXinerama -lXcursor -lXi -lpthread -lm
*/
import "C"
