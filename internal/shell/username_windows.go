package shell

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"derslik/internal/protocol"
)

// studentName is the name of the person logged in, as Windows shows it in
// Settings: the display name of a domain account, the full name of a local
// one, or else the account name. The computer name says little in a lab.
func studentName() string {
	if n := userNameEx(windows.NameDisplay); n != "" { // fails for local accounts
		return protocol.CleanName(n, hostname())
	}
	account := userNameEx(windows.NameSamCompatible) // COMPUTER\user
	_, user, _ := strings.Cut(account, `\`)
	if user == "" {
		return hostname()
	}
	return protocol.CleanName(fullName(user), protocol.CleanName(user, hostname()))
}

func userNameEx(format uint32) string {
	size := uint32(256)
	for range 2 {
		buf := make([]uint16, size)
		err := windows.GetUserNameEx(format, &buf[0], &size)
		if err == nil {
			return windows.UTF16ToString(buf)
		}
		if err != windows.ERROR_MORE_DATA {
			return ""
		}
	}
	return ""
}

// fullName reads the "Full name" of a local account, empty if it has none.
func fullName(user string) string {
	name, err := windows.UTF16PtrFromString(user)
	if err != nil {
		return ""
	}
	var buf *byte
	if windows.NetUserGetInfo(nil, name, 10, &buf) != nil {
		return ""
	}
	defer windows.NetApiBufferFree(buf)
	info := (*windows.UserInfo10)(unsafe.Pointer(buf))
	if info.FullName == nil {
		return ""
	}
	return windows.UTF16PtrToString(info.FullName)
}
