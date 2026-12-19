package identity

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	machineProtection = "dpapi-machine"
	userProtection    = "dpapi-user"
)

const dpapiFlags = windows.CRYPTPROTECT_LOCAL_MACHINE | windows.CRYPTPROTECT_UI_FORBIDDEN

// Without CRYPTPROTECT_LOCAL_MACHINE only the same Windows user can unprotect.
const userFlags = windows.CRYPTPROTECT_UI_FORBIDDEN

func protect(b []byte) ([]byte, error) { return protectWith(b, nil, dpapiFlags) }

func unprotect(b []byte) ([]byte, error) { return unprotectWith(b, nil, dpapiFlags) }

// The binding is DPAPI's optional entropy: without the same bytes Windows does
// not unprotect. The scope is not checked on unprotect, so where the file lies
// matters: see LoadUser.
func protectUser(b, binding []byte) ([]byte, error) { return protectWith(b, binding, userFlags) }

func unprotectUser(b, binding []byte) ([]byte, error) { return unprotectWith(b, binding, userFlags) }

func protectWith(b, entropy []byte, flags uint32) ([]byte, error) {
	in, err := blob(b)
	if err != nil {
		return nil, err
	}
	extra, err := optional(entropy)
	if err != nil {
		return nil, err
	}
	var out windows.DataBlob
	if err := windows.CryptProtectData(in, nil, extra, 0, nil, flags, &out); err != nil {
		return nil, err
	}
	return take(out), nil
}

func unprotectWith(b, entropy []byte, flags uint32) ([]byte, error) {
	in, err := blob(b)
	if err != nil {
		return nil, err
	}
	extra, err := optional(entropy)
	if err != nil {
		return nil, err
	}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(in, nil, extra, 0, nil, flags, &out); err != nil {
		return nil, err
	}
	return take(out), nil
}

func blob(b []byte) (*windows.DataBlob, error) {
	if len(b) == 0 {
		return nil, errors.New("boş veri")
	}
	return &windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}, nil
}

func optional(b []byte) (*windows.DataBlob, error) {
	if len(b) == 0 {
		return nil, nil
	}
	return blob(b)
}

func take(b windows.DataBlob) []byte {
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(b.Data)))
	return append([]byte(nil), unsafe.Slice(b.Data, b.Size)...)
}
