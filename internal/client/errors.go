package client

import "errors"

// Sentinel errors. Wrap underlying details with fmt.Errorf("...: %w", ErrFoo)
// so callers can errors.Is on them.
var (
	ErrNotFound     = errors.New("not found")
	ErrUnauthorized = errors.New("unauthorized")
	ErrRateLimited  = errors.New("rate limited")
	ErrBadRequest   = errors.New("bad request")
	ErrServer       = errors.New("server error")
	// ErrMoved: the library moved (301 library_redirected). The API follows
	// up to three moves itself, so this means a longer chain or a loop.
	// errors.As the error to *MovedError for the next library ID.
	ErrMoved = errors.New("library moved")
	// ErrNoContent: the request was fine but nothing answers it (404
	// no_documentation_found from /v3/search, no_relevant_content from
	// /v3/fetch). A result, not a failure.
	ErrNoContent = errors.New("no matching content")
	// ErrRefused: the API understood the request and will not serve it
	// (402 spending limit, 422 unsafe content or a library it cannot
	// process). Not the caller's usage mistake.
	ErrRefused = errors.New("refused")
)

// MovedError is a 301 library_redirected answer. To is the next library
// ID in the chain (redirectUrl); no documentation was served.
type MovedError struct {
	To      string
	Message string
}

func (e *MovedError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return "library moved to " + e.To
}

func (e *MovedError) Is(target error) bool { return target == ErrMoved }
