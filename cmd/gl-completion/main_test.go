package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestCompletionCandidatesAndScripts(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"et"}, "etch"}, {[]string{"ontology", "sources", "r"}, "remove"},
		{[]string{"link", "--rem"}, "--remove"},
		{[]string{"ontology", "show", "--con"}, "--connections"}, {[]string{"list", "--facet", "ne"}, "neighborhood"},
	} {
		got := completionCandidates(tc.args)
		if len(got) != 1 || got[0] != tc.want {
			t.Fatalf("%v: %v", tc.args, got)
		}
	}
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		var buf bytes.Buffer
		if err := run(&buf, []string{shell}); err != nil {
			t.Fatal(err)
		}
		out := buf.String()
		if !strings.Contains(out, "gl-completion __complete") {
			t.Fatal(out)
		}
	}
}
