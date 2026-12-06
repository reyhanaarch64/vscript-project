package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"geats/engine"
)

func runREPL(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		printTextError(stderr, "error E0001: repl does not accept arguments")
		return 2
	}
	reader := bufio.NewReader(stdin)
	session, err := engine.NewSessionWithIO("<repl>", nil, reader, stdout, stderr)
	if err != nil {
		printError(stderr, err)
		return 1
	}
	status := replLoop(session, reader, stdout, stderr)
	if err := session.Close(); err != nil {
		printError(stderr, err)
		return 1
	}
	return status
}

func replLoop(session *engine.Session, stdin io.Reader, stdout, stderr io.Writer) int {
	reader, ok := stdin.(*bufio.Reader)
	if !ok {
		reader = bufio.NewReader(stdin)
	}
	var pending strings.Builder
	continuation := false
	for {
		prompt := "geats> "
		if continuation {
			prompt = "....> "
		}
		if _, err := io.WriteString(stdout, prompt); err != nil {
			printTextError(stderr, "error E0001: failed to write REPL prompt: "+err.Error())
			return 1
		}
		line, readErr := reader.ReadString('\n')
		if pending.Len() == 0 {
			switch strings.TrimSpace(line) {
			case ":quit", ":q":
				return 0
			case ":help":
				if _, err := io.WriteString(stdout, "enter Geats code; use :quit to exit\n"); err != nil {
					printTextError(stderr, "error E0001: failed to write REPL help: "+err.Error())
					return 1
				}
				if readErr != nil {
					return 0
				}
				continue
			}
		}
		pending.WriteString(line)
		source := pending.String()
		if engine.IsIncompleteInput(source) && readErr == nil {
			continuation = true
			continue
		}
		pending.Reset()
		continuation = false
		if strings.TrimSpace(source) != "" {
			err := session.Eval(source)
			var exitErr *engine.ExitError
			if errors.As(err, &exitErr) {
				if exitErr.CleanupError != nil {
					printError(stderr, exitErr.CleanupError)
					return 1
				}
				return exitErr.Code
			}
			if err != nil {
				printError(stderr, err)
			}
		}
		if readErr != nil {
			if readErr != io.EOF {
				printTextError(stderr, "error E0001: failed to read REPL input: "+readErr.Error())
				return 1
			}
			return 0
		}
	}
}

func runFormat(args []string, stdout, stderr io.Writer) int {
	check := false
	var files []string
	for _, arg := range args {
		if arg == "--check" {
			check = true
			continue
		}
		files = append(files, arg)
	}
	if len(files) == 0 {
		printTextError(stderr, "error E0001: fmt requires one or more .gts files")
		return 2
	}
	files, err := collectSourceFiles(files, false)
	if err != nil {
		printTextError(stderr, "error E0001: "+err.Error())
		return 2
	}
	if len(files) == 0 {
		printTextError(stderr, "error E0001: no .gts files found")
		return 2
	}
	status := 0
	for _, file := range files {
		source, err := os.ReadFile(file)
		if err != nil {
			printTextError(stderr, fmt.Sprintf("error E0001: cannot read %q: %v", file, err))
			status = 1
			continue
		}
		formatted, err := engine.Format(string(source), file)
		if err != nil {
			printError(stderr, err)
			status = 1
			continue
		}
		if check {
			if string(source) != formatted {
				fmt.Fprintf(stderr, "not formatted: %s\n", file)
				status = 1
			}
			continue
		}
		info, err := os.Stat(file)
		if err != nil {
			printTextError(stderr, fmt.Sprintf("error E0001: cannot inspect %q: %v", file, err))
			status = 1
			continue
		}
		if err := os.WriteFile(file, []byte(formatted), info.Mode().Perm()); err != nil {
			printTextError(stderr, fmt.Sprintf("error E0001: cannot write %q: %v", file, err))
			status = 1
		}
	}
	if status == 0 && !check {
		fmt.Fprintf(stdout, "formatted %d file(s)\n", len(files))
	}
	return status
}

func runLint(args []string, stdout, stderr io.Writer) int {
	files, err := collectSourceFiles(args, false)
	if err != nil {
		printTextError(stderr, "error E0001: "+err.Error())
		return 2
	}
	if len(files) == 0 {
		printTextError(stderr, "error E0001: no .gts files found")
		return 2
	}
	var issueCount int
	for _, file := range files {
		source, err := os.ReadFile(file)
		if err != nil {
			printTextError(stderr, fmt.Sprintf("error E0001: cannot read %q: %v", file, err))
			issueCount++
			continue
		}
		issues, err := engine.Lint(string(source), file)
		if err != nil {
			printError(stderr, err)
			issueCount++
			continue
		}
		for _, issue := range issues {
			fmt.Fprintln(stderr, issue.Error())
			issueCount++
		}
	}
	if issueCount > 0 {
		fmt.Fprintf(stdout, "lint found %d issue(s)\n", issueCount)
		return 1
	}
	fmt.Fprintf(stdout, "lint passed (%d file(s))\n", len(files))
	return 0
}

func runTests(args []string, stdout, stderr io.Writer) int {
	files, err := collectSourceFiles(args, true)
	if err != nil {
		printTextError(stderr, "error E0001: "+err.Error())
		return 2
	}
	if len(files) == 0 {
		printTextError(stderr, "error E0001: no test files found (expected *_test.gts)")
		return 2
	}
	passed, failed := 0, 0
	for _, file := range files {
		executable, err := os.Executable()
		if err != nil {
			printTextError(stderr, "error E0001: cannot locate geats executable: "+err.Error())
			return 1
		}
		command := exec.Command(executable, "__test-file", file)
		var childStdout, childStderr strings.Builder
		command.Stdout = &childStdout
		command.Stderr = &childStderr
		err = command.Run()
		if childStdout.Len() > 0 {
			_, _ = io.WriteString(stdout, childStdout.String())
		}
		if childStderr.Len() > 0 {
			_, _ = io.WriteString(stderr, childStderr.String())
		}
		if err != nil {
			failed++
			fmt.Fprintf(stderr, "FAIL %s: %v\n", file, err)
		} else {
			passed++
			fmt.Fprintf(stdout, "PASS %s\n", file)
		}
	}
	fmt.Fprintf(stdout, "%d passed, %d failed\n", passed, failed)
	if failed > 0 {
		return 1
	}
	return 0
}

func runSingleTest(args []string, stderr io.Writer) int {
	if len(args) != 1 {
		printTextError(stderr, "error E0001: internal test command requires one source file")
		return 2
	}
	source, err := os.ReadFile(args[0])
	if err != nil {
		printTextError(stderr, fmt.Sprintf("error E0001: cannot read test file %q: %v", args[0], err))
		return 1
	}
	if err := engine.RunTest(string(source), args[0]); err != nil {
		var exitErr *engine.ExitError
		if errors.As(err, &exitErr) {
			if exitErr.CleanupError != nil {
				printError(stderr, exitErr.CleanupError)
				return 1
			}
			return exitErr.Code
		}
		printError(stderr, err)
		return 1
	}
	return 0
}

func runTrace(args []string, stderr io.Writer) int {
	if len(args) < 1 {
		printTextError(stderr, "error E0001: trace requires a source file")
		return 2
	}
	source, err := os.ReadFile(args[0])
	if err != nil {
		printTextError(stderr, fmt.Sprintf("error E0001: cannot read source file %q: %v", args[0], err))
		return 1
	}
	if err := engine.RunWithTrace(string(source), args[0], args[1:], stderr); err != nil {
		var exitErr *engine.ExitError
		if errors.As(err, &exitErr) {
			if exitErr.CleanupError != nil {
				printError(stderr, exitErr.CleanupError)
				return 1
			}
			return exitErr.Code
		}
		printError(stderr, err)
		return 1
	}
	return 0
}

func runCheck(args []string, stdout, stderr io.Writer) int {
	recursive := false
	var paths []string
	for _, arg := range args {
		switch arg {
		case "-r":
			recursive = true
		default:
			paths = append(paths, arg)
		}
	}
	files, err := collectCheckFiles(paths, recursive)
	if err != nil {
		printTextError(stderr, "error E0001: "+err.Error())
		return 2
	}
	if len(files) == 0 {
		printTextError(stderr, "error E0001: no .gts files found to check")
		return 2
	}

	status := 0
	for _, file := range files {
		source, err := os.ReadFile(file)
		if err != nil {
			printTextError(stderr, fmt.Sprintf("error E0001: cannot read %q: %v", file, err))
			status = 1
			continue
		}
		if err := engine.CheckSyntax(string(source), file); err != nil {
			printError(stderr, err)
			status = 1
		}
	}
	if status == 0 {
		fmt.Fprintf(stdout, "syntax check passed (%d file(s))\n", len(files))
	}
	return status
}

func collectCheckFiles(paths []string, recursive bool) ([]string, error) {
	if len(paths) == 0 {
		paths = []string{"."}
	}
	expanded := make([]string, 0, len(paths))
	for _, path := range paths {
		if strings.ContainsAny(path, "*?[") {
			matches, err := filepath.Glob(path)
			if err != nil {
				return nil, fmt.Errorf("invalid file pattern %q: %w", path, err)
			}
			if len(matches) == 0 {
				return nil, fmt.Errorf("pattern %q matched no paths", path)
			}
			expanded = append(expanded, matches...)
			continue
		}
		expanded = append(expanded, path)
	}

	files := make(map[string]struct{})
	for _, path := range expanded {
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("cannot inspect %q: %w", path, err)
		}
		if !info.IsDir() {
			if filepath.Ext(path) == ".gts" {
				files[path] = struct{}{}
			}
			continue
		}
		if !recursive {
			if filepath.Clean(path) == "." {
				entries, err := os.ReadDir(path)
				if err != nil {
					return nil, fmt.Errorf("cannot scan %q: %w", path, err)
				}
				for _, entry := range entries {
					if !entry.IsDir() && filepath.Ext(entry.Name()) == ".gts" {
						files[filepath.Join(path, entry.Name())] = struct{}{}
					}
				}
			}
			continue
		}
		err = filepath.WalkDir(path, func(file string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() && file != path {
				if entry.Name() == ".git" {
					return filepath.SkipDir
				}
			}
			if !entry.IsDir() && filepath.Ext(file) == ".gts" {
				files[file] = struct{}{}
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("cannot scan %q: %w", path, err)
		}
	}

	result := make([]string, 0, len(files))
	for file := range files {
		result = append(result, file)
	}
	sort.Strings(result)
	return result, nil
}

func collectSourceFiles(paths []string, testsOnly bool) ([]string, error) {
	if len(paths) == 0 {
		paths = []string{"."}
	}
	var files []string
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("cannot inspect %q: %w", path, err)
		}
		if !info.IsDir() {
			if filepath.Ext(path) != ".gts" {
				return nil, fmt.Errorf("%q must use the .gts extension", path)
			}
			files = append(files, path)
			continue
		}
		err = filepath.WalkDir(path, func(file string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() && file != path {
				switch entry.Name() {
				case ".git", ".geats_modules", "dist", "vendor":
					return filepath.SkipDir
				}
			}
			if entry.IsDir() || filepath.Ext(file) != ".gts" {
				return nil
			}
			if !testsOnly || isTestFile(file) {
				files = append(files, file)
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("cannot scan %q: %w", path, err)
		}
	}
	sort.Strings(files)
	return files, nil
}

func isTestFile(path string) bool {
	name := filepath.Base(path)
	return strings.HasSuffix(name, "_test.gts") || strings.HasPrefix(name, "test_")
}
