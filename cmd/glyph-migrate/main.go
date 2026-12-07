// glyph-migrate is the current-directory migration helper. It uses only the Go
// standard library and the user's existing Glyph executable during conversion.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"glyph-lite/internal/migrate"
	"os"
	"os/exec"
	"os/signal"
	"time"
)

func main() {
	glyph := flag.String("glyph", "glyph", "existing Glyph executable")
	skip := flag.Bool("skip-instructions", false, "leave recognized agent instruction files unchanged")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Usage: glyph-migrate [--glyph PATH] [--skip-instructions]\nRun in the project directory containing .glyph, with Glyph writers paused.\nCreates .glyph-lite, verifies it, saves an export/instruction backup, and updates\nrecognized agent instructions. Refuses an existing .glyph-lite.")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(1)
	}
	dir, e := os.Getwd()
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	binary, e := exec.LookPath(*glyph)
	if e != nil {
		fmt.Fprintln(os.Stderr, "glyph-migrate:", e)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	_, e = migrate.Run(dir, func(args ...string) ([]byte, error) {
		request, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		cmd := exec.CommandContext(request, binary, args...)
		cmd.Dir = dir
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, e := cmd.Output()
		if e != nil {
			return nil, fmt.Errorf("glyph %v: %w: %s", args, e, stderr.String())
		}
		return out, nil
	}, migrate.Options{SkipInstructions: *skip}, os.Stdout)
	if e != nil {
		fmt.Fprintln(os.Stderr, "glyph-migrate:", e)
		os.Exit(1)
	}
}
