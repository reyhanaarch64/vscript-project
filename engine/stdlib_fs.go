package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func statPath(path string) (os.FileInfo, bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return info, true, nil
}

func filesystemModule() map[string]interface{} {
	return map[string]interface{}{
		"readFile": func(a []interface{}) (interface{}, error) {
			if len(a) < 1 {
				return nil, fmt.Errorf("std.fs.readFile(path) requires a path")
			}
			data, err := os.ReadFile(formatValue(a[0]))
			if err != nil {
				return nil, err
			}
			return string(data), nil
		},
		"writeFile": func(a []interface{}) (interface{}, error) {
			if len(a) < 2 {
				return nil, fmt.Errorf("std.fs.writeFile(path, data) requires 2 arguments")
			}
			path := formatValue(a[0])
			dir := filepath.Dir(path)
			if dir != "." {
				if err := os.MkdirAll(dir, 0755); err != nil {
					return nil, err
				}
			}
			return nil, os.WriteFile(path, []byte(formatValue(a[1])), 0644)
		},
		"exists": func(a []interface{}) (interface{}, error) {
			if len(a) < 1 {
				return false, fmt.Errorf("std.fs.exists(path) requires a path")
			}
			_, exists, err := statPath(formatValue(a[0]))
			return exists, err
		},
		"isFile": func(a []interface{}) (interface{}, error) {
			if len(a) < 1 {
				return false, fmt.Errorf("std.fs.isFile(path) requires a path")
			}
			info, exists, err := statPath(formatValue(a[0]))
			return exists && !info.IsDir(), err
		},
		"isDir": func(a []interface{}) (interface{}, error) {
			if len(a) < 1 {
				return false, fmt.Errorf("std.fs.isDir(path) requires a path")
			}
			info, exists, err := statPath(formatValue(a[0]))
			return exists && info.IsDir(), err
		},
		"fileSize": func(a []interface{}) (interface{}, error) {
			if len(a) < 1 {
				return nil, fmt.Errorf("std.fs.fileSize(path) requires a path")
			}
			info, err := os.Stat(formatValue(a[0]))
			if err != nil {
				return nil, err
			}
			return float64(info.Size()), nil
		},
		"mkdir": func(a []interface{}) (interface{}, error) {
			if len(a) < 1 {
				return nil, fmt.Errorf("std.fs.mkdir(path) requires a path")
			}
			return nil, os.MkdirAll(formatValue(a[0]), 0755)
		},
		"remove": func(a []interface{}) (interface{}, error) {
			if len(a) < 1 {
				return nil, fmt.Errorf("std.fs.remove(path) requires a path")
			}
			return nil, os.RemoveAll(formatValue(a[0]))
		},
		"copyFile": func(a []interface{}) (interface{}, error) {
			if len(a) < 2 {
				return nil, fmt.Errorf("std.fs.copyFile(src, dst) requires 2 arguments")
			}
			src, dst := formatValue(a[0]), formatValue(a[1])
			data, err := os.ReadFile(src)
			if err != nil {
				return nil, err
			}
			dir := filepath.Dir(dst)
			if dir != "." {
				if err := os.MkdirAll(dir, 0755); err != nil {
					return nil, err
				}
			}
			return nil, os.WriteFile(dst, data, 0644)
		},
		"moveFile": func(a []interface{}) (interface{}, error) {
			if len(a) < 2 {
				return nil, fmt.Errorf("std.fs.moveFile(src, dst) requires 2 arguments")
			}
			dst := formatValue(a[1])
			if dir := filepath.Dir(dst); dir != "." {
				if err := os.MkdirAll(dir, 0755); err != nil {
					return nil, err
				}
			}
			return nil, os.Rename(formatValue(a[0]), dst)
		},
		"listDir": func(a []interface{}) (interface{}, error) {
			path := "."
			if len(a) > 0 {
				path = formatValue(a[0])
			}
			entries, err := os.ReadDir(path)
			if err != nil {
				return nil, err
			}
			out := make([]interface{}, len(entries))
			for i, entry := range entries {
				out[i] = map[string]interface{}{"name": entry.Name(), "dir": entry.IsDir()}
			}
			return newGeatsArray(out), nil
		},
	}
}
