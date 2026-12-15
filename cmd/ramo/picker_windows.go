package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"gioui.org/app"
	"golang.org/x/sys/windows"
)

func windowHandle(e app.ViewEvent) uintptr {
	if v, ok := e.(app.Win32ViewEvent); ok {
		return v.HWND
	}
	return 0
}

// COM methods in IFileOpenDialog and IShellItem, in Windows SDK order.
type fileDialog struct {
	vt *struct {
		query, addRef, release, show                                        uintptr
		types, typeIndex, getIndex, advise, unadvise                        uintptr
		setOptions, getOptions, defaultFolder, folder, getFolder, selection uintptr
		filename, getFilename, title, okLabel, fileLabel, result            uintptr
	}
}
type shellItem struct {
	vt *struct{ query, addRef, release, bind, parent, displayName uintptr }
}

func choose(owner uintptr) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(1) {
		return "", err
	}
	defer windows.CoUninitialize()

	clsid, _ := windows.GUIDFromString("{DC1C5A9C-E88A-4DDE-A5A1-60F82A20AEF7}")
	iid, _ := windows.GUIDFromString("{D57C7288-D4AD-4768-BE02-9D969532D960}")
	create := windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	var dialog *fileDialog
	hr, _, _ := create.Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&dialog)))
	if int32(hr) < 0 {
		return "", fmt.Errorf("Cannot create folder picker (%08x)", uint32(hr))
	}
	self := uintptr(unsafe.Pointer(dialog))
	defer syscall.SyscallN(dialog.vt.release, self)
	var opts uint32
	hr, _, _ = syscall.SyscallN(dialog.vt.getOptions, self, uintptr(unsafe.Pointer(&opts)))
	if int32(hr) < 0 {
		return "", fmt.Errorf("Cannot read folder options")
	}
	const pickFolders = 0x20
	const forceFilesystem = 0x40
	const pathMustExist = 0x800
	hr, _, _ = syscall.SyscallN(dialog.vt.setOptions, self, uintptr(opts|pickFolders|forceFilesystem|pathMustExist))
	if int32(hr) < 0 {
		return "", fmt.Errorf("Cannot configure folder picker")
	}
	title, _ := windows.UTF16PtrFromString("Open Git repository")
	syscall.SyscallN(dialog.vt.title, self, uintptr(unsafe.Pointer(title)))
	hr, _, _ = syscall.SyscallN(dialog.vt.show, self, owner)
	if uint32(hr) == 0x800704c7 {
		return "", nil
	}
	if int32(hr) < 0 {
		return "", fmt.Errorf("Cannot open folder picker (%08x)", uint32(hr))
	}
	var item *shellItem
	hr, _, _ = syscall.SyscallN(dialog.vt.result, self, uintptr(unsafe.Pointer(&item)))
	if int32(hr) < 0 {
		return "", fmt.Errorf("Cannot read selected folder")
	}
	defer syscall.SyscallN(item.vt.release, uintptr(unsafe.Pointer(item)))
	const fileSystemPath = 0x80058000
	var path *uint16
	hr, _, _ = syscall.SyscallN(item.vt.displayName, uintptr(unsafe.Pointer(item)), fileSystemPath, uintptr(unsafe.Pointer(&path)))
	if int32(hr) < 0 {
		return "", fmt.Errorf("Choose a local or network folder")
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(path))
	return windows.UTF16PtrToString(path), nil
}
