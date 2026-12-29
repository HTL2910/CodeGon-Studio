package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// The file dialog runs in its own STA. The browser never supplies a host path.
var pickerThread atomic.Uint32
var pickerUser = syscall.NewLazyDLL("user32.dll")
var pickerTitle, _ = syscall.UTF16PtrFromString("Gọn · Chọn thư mục dự án để đọc và sửa tệp")

func showPicker(cancel bool) bool {
	id := pickerThread.Load()
	if id == 0 {
		return false
	}
	// Target only the standard dialog on the specific thread hosting this picker.
	var hwnd uintptr
	for {
		h, _, _ := pickerUser.NewProc("FindWindowExW").Call(0, hwnd, 0, uintptr(unsafe.Pointer(pickerTitle)))
		if h == 0 {
			return false
		}
		hwnd = h
		owner, _, _ := pickerUser.NewProc("GetWindowThreadProcessId").Call(hwnd, 0)
		if uint32(owner) == id {
			break
		}
	}
	if cancel {
		pickerUser.NewProc("PostMessageW").Call(hwnd, 0x10, 0, 0)
	} else {
		// The executable may have been launched with SW_HIDE. Show the dialog
		// explicitly and raise it once, without leaving it permanently topmost.
		pickerUser.NewProc("ShowWindowAsync").Call(hwnd, 9)
		pos := pickerUser.NewProc("SetWindowPos")
		pos.Call(hwnd, ^uintptr(0), 0, 0, 0, 0, 0x4043)
		pos.Call(hwnd, ^uintptr(1), 0, 0, 0, 0, 0x4003)
		pickerUser.NewProc("SetForegroundWindow").Call(hwnd)
	}
	return true
}

// COM vtable slots from shobjidl_core.h, including inherited interfaces.
type dialogVT struct {
	query, addRef, release, show                                                               uintptr
	fileTypes, typeIndex, getTypeIndex, advise, unadvise                                       uintptr
	setOptions, getOptions, defaultFolder, folder, getFolder, selection, fileName, getFileName uintptr
	setTitle, buttonLabel, fileLabel, getResult                                                uintptr
}
type fileDialog struct{ methods *dialogVT }
type itemVT struct{ query, addRef, release, bind, parent, displayName uintptr }
type shellItem struct{ methods *itemVT }

func chooseFolder() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	tid, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId").Call()
	if !pickerThread.CompareAndSwap(0, uint32(tid)) {
		showPicker(false)
		return "", errors.New("Đang chờ chọn thư mục trong cửa sổ Windows.")
	}
	defer pickerThread.Store(0)
	ole := syscall.NewLazyDLL("ole32.dll")
	failure := func(hr uintptr) error {
		return fmt.Errorf("Không mở được thư mục Windows (0x%08X).", uint32(hr))
	}
	hr, _, _ := ole.NewProc("OleInitialize").Call(0)
	if int32(hr) < 0 {
		return "", failure(hr)
	}
	defer ole.NewProc("OleUninitialize").Call()
	clsid := syscall.GUID{Data1: 0xdc1c5a9c, Data2: 0xe88a, Data3: 0x4dde, Data4: [8]byte{0xa5, 0xa1, 0x60, 0xf8, 0x2a, 0x20, 0xae, 0xf7}}
	iid := syscall.GUID{Data1: 0xd57c7288, Data2: 0xd4ad, Data3: 0x4768, Data4: [8]byte{0xbe, 0x02, 0x9d, 0x96, 0x95, 0x32, 0xd9, 0x60}}
	var dialog *fileDialog
	hr, _, _ = ole.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&dialog)))
	if int32(hr) < 0 {
		return "", failure(hr)
	}
	ptr := uintptr(unsafe.Pointer(dialog))
	defer syscall.SyscallN(dialog.methods.release, ptr)
	var flags uint32
	hr, _, _ = syscall.SyscallN(dialog.methods.getOptions, ptr, uintptr(unsafe.Pointer(&flags)))
	if int32(hr) < 0 {
		return "", failure(hr)
	}
	const pickFolders = 0x20 | 0x40 | 0x800 | 0x8 | 0x2000000 // filesystem, existing, no chdir or MRU
	hr, _, _ = syscall.SyscallN(dialog.methods.setOptions, ptr, uintptr(flags|pickFolders))
	if int32(hr) < 0 {
		return "", failure(hr)
	}
	hr, _, _ = syscall.SyscallN(dialog.methods.setTitle, ptr, uintptr(unsafe.Pointer(pickerTitle)))
	if int32(hr) < 0 {
		return "", failure(hr)
	}
	timer := time.AfterFunc(350*time.Millisecond, func() { showPicker(false) })
	hr, _, _ = syscall.SyscallN(dialog.methods.show, ptr, 0)
	timer.Stop()
	if uint32(hr) == 0x800704c7 {
		return "", nil
	}
	if int32(hr) < 0 {
		return "", failure(hr)
	}
	var item *shellItem
	hr, _, _ = syscall.SyscallN(dialog.methods.getResult, ptr, uintptr(unsafe.Pointer(&item)))
	if int32(hr) < 0 {
		return "", failure(hr)
	}
	obj := uintptr(unsafe.Pointer(item))
	defer syscall.SyscallN(item.methods.release, obj)
	var path *uint16
	hr, _, _ = syscall.SyscallN(item.methods.displayName, obj, 0x80058000, uintptr(unsafe.Pointer(&path)))
	if int32(hr) < 0 || path == nil {
		return "", errors.New("Hãy chọn thư mục trên ổ đĩa cục bộ.")
	}
	defer ole.NewProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(path)))
	n, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("lstrlenW").Call(uintptr(unsafe.Pointer(path)))
	return syscall.UTF16ToString(unsafe.Slice(path, n)), nil
}

func (s *studio) attach(dir string) (project, error) { return s.attachKnown(dir, "") }
func (s *studio) attachKnown(dir, expected string) (project, error) {
	dir = filepath.Clean(dir)
	if !filepath.IsAbs(dir) || len(filepath.VolumeName(dir)) != 2 || dir == filepath.Dir(dir) || strings.EqualFold(dir, base) || strings.EqualFold(dir, filepath.Join(base, archiveDir)) {
		return project{}, errors.New("Chọn một thư mục dự án riêng trên máy.")
	}
	info, err := os.Lstat(dir)
	if err != nil || !plain(info) || !info.IsDir() {
		return project{}, errors.New("Không tìm thấy thư mục đã chọn hoặc thư mục là liên kết. Hãy mở lại thư mục.")
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		return project{}, err
	}
	keep := false
	defer func() {
		if !keep {
			r.Close()
		}
	}()
	// Selecting a managed Git project via Explorer must open the same history.
	if expected == "" && strings.EqualFold(filepath.Dir(dir), filepath.Join(base, "Projects")) && validSegment(filepath.Base(dir)) && managed(r) {
		result, err := s.handle(r, projectOp{Action: "read", Name: filepath.Base(dir)})
		if err != nil {
			return project{}, err
		}
		return result.(project), nil
	}
	identity, err := folderIdentity(r)
	if err != nil {
		return project{}, err
	}
	id := folderRef{dir, identity}.id()
	if expected != "" && id != expected {
		return project{}, errors.New("Thư mục đã bị thay thế. Hãy chọn lại để tiếp tục.")
	}
	p, err := s.handle(r, projectOp{Action: "read", Name: id})
	if err != nil {
		return project{}, err
	}
	if expected == "" {
		if _, err = registerFolder(r, dir); err != nil {
			return project{}, err
		}
	}
	if s.external != nil {
		s.external.Close()
	}
	s.external = r
	s.extID = id
	keep = true
	return p.(project), nil
}
