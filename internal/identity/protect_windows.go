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

func protect(b []byte) ([]byte, error) { return protectWith(b, dpapiFlags) }

func unprotect(b []byte) ([]byte, error) { return unprotectWith(b, dpapiFlags) }

func protectUser(b []byte) ([]byte, error) { return protectWith(b, userFlags) }

func unprotectUser(b []byte) ([]byte, error) { return unprotectWith(b, userFlags) }

func protectWith(b []byte, flags uint32) ([]byte, error) {
	in, err := blob(b)
	if err != nil {
		return nil, err
	}
	var out windows.DataBlob
	if err := windows.CryptProtectData(in, nil, nil, 0, nil, flags, &out); err != nil {
		return nil, err
	}
	return take(out), nil
}

func unprotectWith(b []byte, flags uint32) ([]byte, error) {
	in, err := blob(b)
	if err != nil {
		return nil, err
	}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(in, nil, nil, 0, nil, flags, &out); err != nil {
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

func take(b windows.DataBlob) []byte {
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(b.Data)))
	return append([]byte(nil), unsafe.Slice(b.Data, b.Size)...)
}
