package cli

import (
	"errors"
	"glyph-lite/internal/store"
	"strings"
)

type commandError struct {
	code string
	err  error
}

func (e commandError) Error() string { return e.err.Error() }
func (e commandError) Unwrap() error { return e.err }
func ontologyErrorCode(err error) string {
	var coded commandError
	if errors.As(err, &coded) {
		return coded.code
	}
	switch {
	case errors.Is(err, store.ErrOntologyCompile):
		return "compile_error"
	case errors.Is(err, store.ErrArticleSource):
		return "invalid_arguments"
	case errors.Is(err, store.ErrOntologyProposal):
		return "invalid_payload"
	case errors.Is(err, store.ErrOntologyRevision):
		return "revision_conflict"
	case errors.Is(err, store.ErrOntologyStale):
		return "stale_input"
	default:
		return "invalid_arguments"
	}
}
func ontologyOperationError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, store.ErrOntologyCompile) || errors.Is(err, store.ErrArticleSource) || errors.Is(err, store.ErrOntologyProposal) || errors.Is(err, store.ErrOntologyRevision) || errors.Is(err, store.ErrOntologyStale) {
		return err
	}
	return commandError{"io_error", err}
}
func requestedJSON(args []string) bool {
	enabled := false
	for _, arg := range args {
		if arg == "--" {
			break
		}
		if arg == "--json" || strings.EqualFold(arg, "--json=true") {
			enabled = true
		}
		if strings.EqualFold(arg, "--json=false") {
			enabled = false
		}
	}
	return enabled
}
