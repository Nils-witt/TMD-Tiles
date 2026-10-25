package httputil

import (
	"errors"
	"fmt"
	"net/url"
)

// ErrInvalidBaseURL reports a base URL ValidateBaseURL rejects.
var ErrInvalidBaseURL = errors.New("invalid base url")

// ValidateBaseURL accepts the base URL of another server this one sends
// credentials to, such as a sync remote: an absolute https:// URL with a host
// and no user info, query or fragment. http:// is accepted only if allowHTTP
// is set, e.g. for a server on a trusted internal network.
func ValidateBaseURL(raw string, allowHTTP bool) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidBaseURL, err)
	}

	switch {
	case u.Scheme == "http" && !allowHTTP:
		return fmt.Errorf("%w: it must use https", ErrInvalidBaseURL)
	case u.Scheme != "https" && u.Scheme != "http":
		return fmt.Errorf("%w: it must be an absolute https url", ErrInvalidBaseURL)
	case u.Host == "" || u.Hostname() == "":
		return fmt.Errorf("%w: it has no host", ErrInvalidBaseURL)
	case u.User != nil:
		return fmt.Errorf("%w: it must not contain credentials", ErrInvalidBaseURL)
	case u.RawQuery != "" || u.ForceQuery || u.Fragment != "":
		return fmt.Errorf("%w: it must not have a query or fragment", ErrInvalidBaseURL)
	}

	return nil
}
