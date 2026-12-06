package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"geats/engine"
)

var version = "0.4.0"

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
	fmt.Fprintln(w, "  geats --help")
	fmt.Fprintln(w, "  geats --version")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Run, test, format, lint, or trace Geats programs.")
	fmt.Fprintln(w, "Script arguments are available through std.os.args().")
}
