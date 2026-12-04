package engine

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
)

func osModule(runtimeState *moduleRuntime) map[string]interface{} {
	return map[string]interface{}{
		"run": osRunBuiltin,
		"cwd": func(args []interface{}) (interface{}, error) {
			if len(args) != 0 {
				return nil, fmt.Errorf("std.os.cwd() tidak menerima argumen")
			}
			return os.Getwd()
		},
		"chdir": func(args []interface{}) (interface{}, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("std.os.chdir(path) membutuhkan 1 argumen")
			}
			path, ok := args[0].(string)
			if !ok {
				return nil, fmt.Errorf("path std.os.chdir() harus berupa string")
			}
			return nil, os.Chdir(path)
		},
		"args": func(args []interface{}) (interface{}, error) {
			if len(args) != 0 {
				return nil, fmt.Errorf("std.os.args() tidak menerima argumen")
			}
			values := make([]interface{}, len(runtimeState.programArgs))
			for i, arg := range runtimeState.programArgs {
				values[i] = arg
			}
			return values, nil
		},
		"platform": runtime.GOOS,
		"arch":     runtime.GOARCH,
	}
}

func osRunBuiltin(args []interface{}) (interface{}, error) {
	if len(args) < 2 || len(args) > 3 {
		return nil, fmt.Errorf("std.os.run(program, args, options?) membutuhkan 2 atau 3 argumen")
	}
	program, ok := args[0].(string)
	if !ok || program == "" {
		return nil, fmt.Errorf("program std.os.run() harus berupa string yang tidak kosong")
	}
	programArgs, ok := args[1].([]interface{})
	if !ok {
		return nil, fmt.Errorf("args std.os.run() harus berupa array string")
	}
	argv := make([]string, len(programArgs))
	for i, arg := range programArgs {
		value, ok := arg.(string)
		if !ok {
			return nil, fmt.Errorf("argumen ke-%d std.os.run() harus berupa string", i+1)
		}
		argv[i] = value
	}

	command := exec.Command(program, argv...)
	if len(args) == 3 {
		options, ok := args[2].(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("options std.os.run() harus berupa object")
		}
		for name := range options {
			if name != "cwd" {
				return nil, fmt.Errorf("option std.os.run() tidak dikenal: %q", name)
			}
		}
		if cwd, ok := options["cwd"]; ok {
			value, ok := cwd.(string)
			if !ok {
				return nil, fmt.Errorf("options.cwd std.os.run() harus berupa string")
			}
			command.Dir = value
		}
	}

	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	exitCode := 0
	if err != nil {
		var exitError *exec.ExitError
		if !errors.As(err, &exitError) {
			return nil, fmt.Errorf("gagal menjalankan %q: %w", program, err)
		}
		exitCode = exitError.ExitCode()
	}
	return map[string]interface{}{
		"exitCode": float64(exitCode),
		"stdout":   stdout.String(),
		"stderr":   stderr.String(),
	}, nil
}
