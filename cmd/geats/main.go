package main

import (
	"fmt"
	"os"

	"geats/engine"
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		printUsage()
		os.Exit(2)
	}
	if args[0] == "--version" || args[0] == "-v" {
		fmt.Println("geats 0.1.0")
		return
	}

	file := args[0]
	programArgs := args[1:]
	if file == "run" {
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "kesalahan: file sumber belum diberikan")
			printUsage()
			os.Exit(2)
		}
		file = args[1]
		programArgs = args[2:]
	}

	source, err := os.ReadFile(file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "kesalahan membaca %s: %v\n", file, err)
		os.Exit(1)
	}

	if err := engine.RunWithArgs(string(source), file, programArgs); err != nil {
		fmt.Fprintf(os.Stderr, "kesalahan: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("penggunaan: geats <file.gts>")
	fmt.Println("           geats run <file.gts>")
	fmt.Println("           geats --version")
}
