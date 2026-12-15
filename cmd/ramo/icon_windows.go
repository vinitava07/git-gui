package main

import "golang.org/x/sys/windows"

//go:generate go run github.com/tc-hib/go-winres@v0.3.3 make --in windows_resources.json --out ramo_icon --arch amd64,arm64,386

var (
	iconUser32       = windows.NewLazySystemDLL("user32.dll")
	iconLoadImage    = iconUser32.NewProc("LoadImageW")
	iconPostMessage  = iconUser32.NewProc("PostMessageW")
	iconGetModule    = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW")
	iconSystemMetric = iconUser32.NewProc("GetSystemMetrics")
)

func setWindowIcon(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	const (
		ramoIconResource = 1
		imageIcon        = 1
		loadShared       = 0x8000
		setIcon          = 0x0080
	)
	instance, _, _ := iconGetModule.Call(0)
	if instance == 0 {
		return
	}
	for _, size := range []struct{ kind, width, height uintptr }{
		{0, 49, 50}, // ICON_SMALL, SM_CXSMICON, SM_CYSMICON
		{1, 11, 12}, // ICON_BIG, SM_CXICON, SM_CYICON
	} {
		w, _, _ := iconSystemMetric.Call(size.width)
		h, _, _ := iconSystemMetric.Call(size.height)
		handle, _, _ := iconLoadImage.Call(instance, ramoIconResource, imageIcon, w, h, loadShared)
		if handle != 0 {
			iconPostMessage.Call(hwnd, setIcon, size.kind, handle)
		}
	}
}
