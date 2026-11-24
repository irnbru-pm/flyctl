//go:build irnbru && darwin

package irnbru

import (
	"os"
	"syscall"
)

func Enable() {
	syscall.CloseOnExec(3)
	store.fd = os.NewFile(3, "IrnBru broker")
	Enabled = true
}
