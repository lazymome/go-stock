package sandbox

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

func LoadConfig(base string) Config {
	cfg := Config{TimeoutSeconds: 60}
	b, err := os.ReadFile(filepath.Join(base, "sandbox", "config.json"))
	if err == nil {
		_ = json.Unmarshal(b, &cfg)
	}
	if cfg.TimeoutSeconds < 1 || cfg.TimeoutSeconds > 300 {
		cfg.TimeoutSeconds = 60
	}
	return cfg
}
func SaveConfig(base string, cfg Config) error {
	if cfg.TimeoutSeconds < 1 || cfg.TimeoutSeconds > 300 {
		return errors.New("命令时限必须为 1–300 秒")
	}
	dir := filepath.Join(base, "sandbox")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "config.json"), b, 0600)
}

// Snapshot rejects all links (including Windows reparse points) before a descriptor-
// rooted read. The snapshot only contains explicitly imported data and local skills.
func Snapshot(directory, prefix string) ([]File, error) {
	info, err := os.Lstat(directory)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return nil, errors.New("输入根目录不可为链接或目录联接")
	}
	root, err := os.OpenRoot(directory)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var files []File
	total := 0
	visited := 0
	err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if name == "." {
			return nil
		}
		visited++
		if visited > MaxFiles*2 {
			return errors.New("输入目录条目过多")
		}
		if e = SafeName(name); e != nil {
			return e
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		if info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0 {
			return errors.New("输入目录包含链接或特殊文件")
		}
		if d.IsDir() {
			return nil
		}
		if !info.Mode().IsRegular() {
			return errors.New("仅支持普通输入文件")
		}
		f, e := root.Open(name)
		if e != nil {
			return e
		}
		defer f.Close()
		if e = checkRegular(f); e != nil {
			return e
		}
		data, e := io.ReadAll(io.LimitReader(f, int64(MaxTransfer-total+1)))
		if e != nil {
			return e
		}
		total += len(data)
		if total > MaxTransfer {
			return errors.New("输入总量超过 64 MiB")
		}
		files = append(files, File{Path: prefix + filepath.ToSlash(name), Data: data})
		if len(files) > MaxFiles {
			return errors.New("输入文件过多")
		}
		return nil
	})
	return files, err
}

func ReadSelectedFile(name string) (File, error) {
	info, err := os.Lstat(name)
	if err != nil {
		return File{}, err
	}
	if !info.Mode().IsRegular() {
		return File{}, errors.New("请选择普通文件，不支持链接")
	}
	f, err := os.Open(name)
	if err != nil {
		return File{}, err
	}
	defer f.Close()
	if err = checkRegular(f); err != nil {
		return File{}, err
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxTransfer+1))
	if err != nil {
		return File{}, err
	}
	file := File{Path: filepath.Base(name), Data: data}
	if err = ValidateFiles([]File{file}); err != nil {
		return File{}, err
	}
	return file, nil
}
