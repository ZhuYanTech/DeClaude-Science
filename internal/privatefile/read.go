// Package privatefile reads settings in the current user's workspace.
package privatefile

import (
	"errors"
	"golang.org/x/sys/unix"
	"io"
	"os"
	"syscall"
)

func Read(name string, limit int64) ([]byte, error) {
	f, err := os.OpenFile(name, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	meta, ok := st.Sys().(*syscall.Stat_t)
	if !ok || int(meta.Uid) != os.Getuid() || meta.Nlink != 1 || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		return nil, errors.New("配置文件必须是当前用户的私有普通文件")
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(b)) > limit {
		return nil, errors.New("配置文件超过大小限制")
	}
	return b, err
}
