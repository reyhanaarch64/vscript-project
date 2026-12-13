package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"geats/engine"
)

var version = "0.9.0"

type serveOptions struct {
	directory string
	bind      string
	port      int
	debug     bool
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	switch args[0] {
	case "--help", "-h":
		printUsage(stdout)
		return 0
	case "--version", "-v":
		fmt.Fprintf(stdout, "geats %s\n", version)
		return 0
	case "-u", "--update":
		if len(args) != 1 {
			printTextError(stderr, "error E0001: -u does not accept additional arguments")
			return 2
		}
		if err := updateGeats(os.Stdin, stdout); err != nil {
			printTextError(stderr, "error E0001: "+err.Error())
			return 1
		}
		return 0
	case "-e", "--eval":
		return runEval(args[1:], stderr)
	case "--check", "-c":
		return runCheck(args[1:], stdout, stderr)
	case "repl":
		return runREPL(args[1:], os.Stdin, stdout, stderr)
	case "fmt":
		return runFormat(args[1:], stdout, stderr)
	case "lint":
		return runLint(args[1:], stdout, stderr)
	case "test":
		return runTests(args[1:], stdout, stderr)
	case "trace":
		return runTrace(args[1:], stderr)
	case "serve":
		return runServe(args[1:], stdout, stderr)
	case "__test-file":
		return runSingleTest(args[1:], stderr)
	}

	file := args[0]
	programArgs := args[1:]
	if file == "run" {
		if len(args) < 2 {
			printTextError(stderr, "error E0001: source file was not provided")
			printUsage(stderr)
			return 2
		}
		file = args[1]
		programArgs = args[2:]
	}

	source, err := os.ReadFile(file)
	if err != nil {
		printTextError(stderr, fmt.Sprintf("error E0001: cannot read source file %q: %v", file, err))
		return 1
	}
	return runSource(string(source), file, programArgs, stderr)
}

func runServe(args []string, stdout, stderr io.Writer) int {
	options, help, err := parseServeArgs(args)
	if help {
		printServeUsage(stdout)
		return 0
	}
	if err != nil {
		printTextError(stderr, "error E0001: "+err.Error())
		printServeUsage(stderr)
		return 2
	}
	info, err := os.Stat(options.directory)
	if err != nil {
		printTextError(stderr, fmt.Sprintf("error E0001: cannot access directory %q: %v", options.directory, err))
		return 2
	}
	if !info.IsDir() {
		printTextError(stderr, fmt.Sprintf("error E0001: path %q is not a directory", options.directory))
		return 2
	}
	if err := engine.ServeStaticHTTP(options.directory, options.bind, options.port, options.debug, stdout, stderr); err != nil {
		printError(stderr, err)
		return 1
	}
	return 0
}

func parseServeArgs(args []string) (serveOptions, bool, error) {
	options := serveOptions{
		directory: ".",
		bind:      "127.0.0.1",
		port:      8080,
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--help" || arg == "-h" {
			return options, true, nil
		}
		name, value, hasValue := strings.Cut(arg, "=")
		switch name {
		case "--directory", "-d", "--bind", "-b", "--port", "-p":
		case "--debug-mode":
			if hasValue {
				return options, false, fmt.Errorf("--debug-mode does not accept a value")
			}
			options.debug = true
			continue
		default:
			return options, false, fmt.Errorf("unknown serve option %q", arg)
		}
		if !hasValue {
			if i+1 >= len(args) {
				return options, false, fmt.Errorf("option %s requires a value", name)
			}
			i++
			value = args[i]
		}
		switch name {
		case "--directory", "-d":
			if value == "" {
				return options, false, fmt.Errorf("directory must not be empty")
			}
			options.directory = value
		case "--bind", "-b":
			if value == "" {
				return options, false, fmt.Errorf("bind address must not be empty")
			}
			options.bind = value
		case "--port", "-p":
			port, err := strconv.Atoi(value)
			if err != nil || port < 0 || port > 65535 {
				return options, false, fmt.Errorf("port must be an integer between 0 and 65535")
			}
			options.port = port
		}
	}
	return options, false, nil
}

func printServeUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: geats serve [-d|--directory DIR] [-b|--bind ADDRESS] [-p|--port PORT] [--debug-mode]")
	fmt.Fprintln(w, "Defaults: directory ., bind 127.0.0.1, port 8080.")
	fmt.Fprintln(w, "Directory listings are enabled when no index.html is present.")
	fmt.Fprintln(w, "--debug-mode injects browser error, console, fetch, and XHR reporting into HTML files.")
}

func runEval(args []string, stderr io.Writer) int {
	if len(args) == 0 {
		printTextError(stderr, "error E0001: -e requires inline Geats code")
		return 2
	}
	return runSource(args[0], "<eval>", args[1:], stderr)
}

func runSource(source, filename string, args []string, stderr io.Writer) int {
	if err := engine.RunWithArgs(source, filename, args); err != nil {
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

func printError(w io.Writer, err error) {
	printTextError(w, engine.FormatError(err))
}

func printTextError(w io.Writer, message string) {
	fmt.Fprintln(w, colorizeError(message, supportsColor(w)))
}

func formatError(err error, color bool) string {
	return colorizeError(engine.FormatError(err), color)
}

func colorizeError(message string, color bool) string {
	if color {
		message = "\x1b[31m" + message + "\x1b[0m"
	}
	return message
}

func supportsColor(w io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	file, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  geats <file.gts> [args...]")
	fmt.Fprintln(w, "  geats run <file.gts> [args...]")
	fmt.Fprintln(w, "  geats -e <code> [args...]")
	fmt.Fprintln(w, "  geats --check|-c [-r] [file.gts|pattern...]")
	fmt.Fprintln(w, "  geats repl")
	fmt.Fprintln(w, "  geats fmt [--check] <file-or-directory>...")
	fmt.Fprintln(w, "  geats lint [file-or-directory]...")
	fmt.Fprintln(w, "  geats test [file-or-directory]...")
	fmt.Fprintln(w, "  geats trace <file.gts> [args...]")
	fmt.Fprintln(w, "  geats serve [-d|--directory DIR] [-b|--bind ADDRESS] [-p|--port PORT] [--debug-mode]")
	fmt.Fprintln(w, "  geats --help")
	fmt.Fprintln(w, "  geats --version")
	fmt.Fprintln(w, "  geats -u|--update")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Run, test, format, lint, trace, or serve files with Geats.")
	fmt.Fprintln(w, "Script arguments are available through std.os.args().")
}
