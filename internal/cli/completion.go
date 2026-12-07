package cli

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Completion scripts ask the CLI for command/flag candidates so they stay in
// sync with help. Shells retain their own filesystem completion fallback.
func (a *app) completion(args []string) error {
	if len(args) == 0 || slices.Contains(args, "--help") || slices.Contains(args, "-h") {
		_, err := fmt.Fprintln(a.out, "Usage: gl completion bash|zsh|fish|powershell\n\nPrint a shell completion script. Source it in your shell or save it in its completion directory.")
		return err
	}
	if len(args) != 1 {
		return fmt.Errorf("completion expects one shell")
	}
	script, ok := completionScripts[args[0]]
	if !ok {
		return fmt.Errorf("unsupported shell %q (bash, zsh, fish, powershell)", args[0])
	}
	_, err := fmt.Fprint(a.out, script)
	return err
}
func (a *app) complete(args []string) error {
	for _, candidate := range completionCandidates(args) {
		if _, err := fmt.Fprintln(a.out, candidate); err != nil {
			return err
		}
	}
	return nil
}
func completionCandidates(args []string) []string {
	prefix := ""
	if len(args) > 0 {
		prefix = args[len(args)-1]
		args = args[:len(args)-1]
	}
	cmd, sub, action := "", "", ""
	previous := ""
	skipValue := false
	for _, arg := range args {
		previous = arg
		if skipValue {
			skipValue = false
			continue
		}
		if arg == "--" {
			return nil
		}
		if strings.HasPrefix(arg, "-") {
			name, _, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
			if !hasValue && strings.Contains(" summary s type t tag ref graph facet as direction since until revision limit depth budget offset connections view after ", " "+name+" ") {
				skipValue = true
			}
			continue
		}
		if cmd == "" {
			cmd = arg
		} else if cmd == "help" {
			cmd = arg
		} else if cmd == "ontology" && sub == "" {
			sub = arg
		} else if cmd == "ontology" && sub == "sources" && action == "" {
			action = arg
		}
	}
	candidates := []string{}
	if skipValue {
		switch previous {
		case "--facet":
			candidates = strings.Fields("id pin card body neighborhood raw")
		case "--direction":
			candidates = strings.Fields("both in out")
		case "--view":
			candidates = strings.Fields("topics concepts")
		}
	} else if strings.HasPrefix(prefix, "-") {
		flags := "json help"
		if cmd == "" {
			flags += " version"
		} else if cmd == "ontology" {
			key := sub
			if key == "" {
				key = "overview"
			}
			flags += " " + ontologyFlags[key]
		} else {
			flags += " " + commandFlags[cmd]
		}
		for _, f := range strings.Fields(flags) {
			if len(f) > 1 {
				candidates = append(candidates, "--"+f)
			} else {
				candidates = append(candidates, "-"+f)
			}
		}
	} else if cmd == "" || cmd == "help" {
		for name := range commandFlags {
			candidates = append(candidates, name)
		}
		candidates = append(candidates, "ontology", "completion", "help")
	} else if cmd == "ontology" && sub == "" {
		candidates = strings.Fields("show inventory export validate apply sources articles")
	} else if cmd == "ontology" && sub == "sources" && action == "" {
		candidates = strings.Fields("add remove list")
	} else if cmd == "completion" {
		candidates = strings.Fields("bash zsh fish powershell")
	}
	out := []string{}
	for _, c := range candidates {
		if strings.HasPrefix(c, prefix) {
			out = append(out, c)
		}
	}
	sort.Strings(out)
	return out
}

var completionScripts = map[string]string{
	"bash": `# gl completion for bash
_gl_complete() {
  local candidate
  COMPREPLY=()
  while IFS= read -r candidate; do
    COMPREPLY+=("$candidate")
  done < <(gl __complete "${COMP_WORDS[@]:1:COMP_CWORD}")
}
complete -o default -o bashdefault -F _gl_complete gl
`,
	"zsh": `#compdef gl
_gl_complete() {
  local -a candidates
  candidates=("${(@f)$(gl __complete "${words[@]:1:$((CURRENT-1))}")}")
  if [[ -n "${candidates[1]}" ]]; then
    compadd -- "${candidates[@]}"
  else
    _files
  fi
}
compdef _gl_complete gl
`,
	"fish": `# gl completion for fish
function __gl_complete
  set -l current (commandline -ct)
  gl __complete (commandline -opc)[2..-1] "$current"
end
complete -c gl -a '(__gl_complete)'
`,
	"powershell": `# gl completion for PowerShell
Register-ArgumentCompleter -Native -CommandName gl -ScriptBlock {
  param($wordToComplete, $commandAst, $cursorPosition)
  $args = @($commandAst.CommandElements | Select-Object -Skip 1 | Where-Object { $_.Extent.EndOffset -lt $cursorPosition -and $_.Extent.Text -ne $wordToComplete } | ForEach-Object { $_.Extent.Text })
  $args += $wordToComplete
  gl __complete @args | ForEach-Object {
    [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
  }
}
`,
}
