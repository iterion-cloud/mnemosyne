//go:build unix

package federation

import (
	"os"
	"syscall"
)

func private(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == uint32(os.Geteuid()) && stat.Nlink == 1 &&
		(info.Mode() == 0400 || info.Mode() == 0600)
}
