//go:build windows

package sandbox

import (
	"errors"
	"golang.org/x/sys/windows"
	"os"
)

func checkRegular(f *os.File) error {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info); err != nil {
		return err
	}
	if info.NumberOfLinks != 1 || info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		return errors.New("拒绝链接、目录联接或特殊文件")
	}
	return nil
}
