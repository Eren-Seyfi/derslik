//go:build !windows

package shell

import (
	"os/user"

	"derslik/internal/protocol"
)

// studentName is the name of the person logged in.
func studentName() string {
	u, err := user.Current()
	if err != nil {
		return hostname()
	}
	return protocol.CleanName(u.Name, protocol.CleanName(u.Username, hostname()))
}
