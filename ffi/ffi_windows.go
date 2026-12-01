//go:build windows

package ffi

import (
	"fmt"
	"sync"
	"syscall"
	"unsafe"
)

const MaxStringLen = 1 << 20

type Library struct {
	Handle syscall.Handle
	Path   string
}

func LoadLibrary(path string) (*Library, error) {
	h, err := syscall.LoadLibrary(path)
	if err != nil {
		return nil, err
	}
	return &Library{Handle: h, Path: path}, nil
}

func (l *Library) GetSymbol(name string) (uintptr, error) {
	return syscall.GetProcAddress(l.Handle, name)
}

func (l *Library) Close() {
	syscall.FreeLibrary(l.Handle)
}

func CallInt(fn uintptr, args ...uintptr) (uintptr, error) {
	r1, _, err := syscall.SyscallN(fn, args...)
	if err != 0 {
		return 0, err
	}
	return r1, nil
}

func CallVoid(fn uintptr, args ...uintptr) error {
	_, _, err := syscall.SyscallN(fn, args...)
	if err != 0 {
		return err
	}
	return nil
}

//go:nocheckptr
func ReadString(ptr uintptr) string {
	if ptr == 0 {
		return ""
	}
	var buf []byte
	for i := 0; i < MaxStringLen; i++ {
		b := *(*byte)(unsafe.Pointer(ptr + uintptr(i)))
		if b == 0 {
			return string(buf)
		}
		buf = append(buf, b)
	}
	return string(buf)
}

var (
	stringMu    sync.Mutex
	stringStore = make(map[uintptr][]byte)
)

func WriteString(s string) (uintptr, error) {
	if len(s) > MaxStringLen {
		return 0, fmt.Errorf("string exceeds %d bytes", MaxStringLen)
	}
	b := append([]byte(s), 0)
	ptr := uintptr(unsafe.Pointer(&b[0]))
	stringMu.Lock()
	stringStore[ptr] = b
	stringMu.Unlock()
	return ptr, nil
}

func FreeString(ptr uintptr) {
	stringMu.Lock()
	delete(stringStore, ptr)
	stringMu.Unlock()
}
