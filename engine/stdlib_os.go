package engine

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
)

func exitBuiltin(args []interface{}) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("exit(code) requires 1 argument")
	}
	if !isNumeric(args[0]) {
		return nil, fmt.Errorf("exit(code) must be an integer between 0 and 255")
	}
	value, err := numericValue(args[0])
	if err != nil {
		return nil, fmt.Errorf("exit(code) must be an integer between 0 and 255")
	}
	code, ok := exactIntFromFloat(value)
	if !ok || code < 0 || code > 255 {
		return nil, fmt.Errorf("exit(code) must be an integer between 0 and 255")
	}
	panic(programExitSignal{code: code})
}

func osModule(runtimeState *moduleRuntime) map[string]interface{} {
	return map[string]interface{}{
		"run": osRunBuiltin,
		"cwd": func(args []interface{}) (interface{}, error) {
			if len(args) != 0 {
				return nil, fmt.Errorf("std.os.cwd() does not accept arguments")
			}
			return os.Getwd()
		},
		"chdir": func(args []interface{}) (interface{}, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("std.os.chdir(path) requires 1 argument")
			}
			path, ok := args[0].(string)
			if !ok {
				return nil, fmt.Errorf("std.os.chdir() path must be a string")
			}
			return nil, os.Chdir(path)
		},
		"args": func(args []interface{}) (interface{}, error) {
			if len(args) != 0 {
				return nil, fmt.Errorf("std.os.args() does not accept arguments")
			}
			values := make([]interface{}, len(runtimeState.programArgs))
			for i, arg := range runtimeState.programArgs {
				values[i] = arg
			}
			return newGeatsArray(values), nil
		},
		"platform": runtime.GOOS,
		"arch":     runtime.GOARCH,
	}
}

func osRunBuiltin(args []interface{}) (interface{}, error) {
	if len(args) < 2 || len(args) > 3 {
		return nil, fmt.Errorf("std.os.run(program, args, options?) requires 2 or 3 arguments")
	}
	program, ok := args[0].(string)
	if !ok || program == "" {
		return nil, fmt.Errorf("std.os.run() program must be a non-empty string")
	}
	programArgs, ok := arrayValues(args[1])
	if !ok {
		return nil, fmt.Errorf("std.os.run() args must be an array of strings")
	}
	argv := make([]string, len(programArgs))
	for i, arg := range programArgs {
		value, ok := arg.(string)
		if !ok {
			return nil, fmt.Errorf("std.os.run() argument %d must be a string", i+1)
		}
		argv[i] = value
	}

	command := exec.Command(program, argv...)
	if len(args) == 3 {
		options, ok := args[2].(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("std.os.run() options must be an object")
		}
		for name := range options {
			if name != "cwd" {
				return nil, fmt.Errorf("unknown std.os.run() option %q", name)
			}
		}
		if cwd, ok := options["cwd"]; ok {
			value, ok := cwd.(string)
			if !ok {
				return nil, fmt.Errorf("std.os.run() option cwd must be a string")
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
			return nil, fmt.Errorf("failed to run %q: %w", program, err)
		}
		exitCode = exitError.ExitCode()
	}
	return map[string]interface{}{
		"exitCode": float64(exitCode),
		"stdout":   stdout.String(),
		"stderr":   stderr.String(),
	}, nil
}
