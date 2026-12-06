//go:build !windows

package sandbox

import (
	"errors"
	"os"
	"syscall"
)

func checkRegular(f *os.File) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !info.Mode().IsRegular() || !ok || st.Nlink != 1 {
		return errors.New("拒绝链接或特殊文件")
	}
	return nil
}
