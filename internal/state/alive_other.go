//go:build !unix

package state

import "os"

func alive(pid int) bool {
	p, err := os.FindProcess(pid) // on Windows this fails if it isn't running
	if err != nil {
		return false
	}
	p.Release()
	return true
}
