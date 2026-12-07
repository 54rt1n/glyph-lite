// gl-export-glyph is a separate, optional migration utility. The gl executable
// never invokes other programs. Migration invokes an already-installed glyph.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"glyph-lite/internal/migrate"
	"os"
	"os/exec"
	"time"
)

func main() {
	source := flag.String("source", ".", "original Glyph project directory (pause its writers)")
	binary := flag.String("glyph", "glyph", "existing glyph executable path")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected positional arguments")
		os.Exit(1)
	}
	b, e := migrate.Export(func(args ...string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, *binary, args...)
		cmd.Dir = *source
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, e := cmd.Output()
		if e != nil {
			return nil, fmt.Errorf("glyph %v: %w: %s", args, e, stderr.String())
		}
		return out, nil
	})
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	if e = json.NewEncoder(os.Stdout).Encode(b); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
