package identity

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

const machineProtection = "dpapi-machine"

const dpapiFlags = windows.CRYPTPROTECT_LOCAL_MACHINE | windows.CRYPTPROTECT_UI_FORBIDDEN

func protect(b []byte) ([]byte, error) {
	in, err := blob(b)
	if err != nil {
		return nil, err
	}
	var out windows.DataBlob
	if err := windows.CryptProtectData(in, nil, nil, 0, nil, dpapiFlags, &out); err != nil {
		return nil, err
	}
	return take(out), nil
}

func unprotect(b []byte) ([]byte, error) {
	in, err := blob(b)
	if err != nil {
		return nil, err
	}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(in, nil, nil, 0, nil, dpapiFlags, &out); err != nil {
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
