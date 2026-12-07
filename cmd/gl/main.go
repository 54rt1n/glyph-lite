package main

import (
	"glyph-lite/internal/cli"
	"os"
)

func main() { os.Exit(cli.Execute(os.Args[1:], ".", os.Stdin, os.Stdout, os.Stderr)) }
