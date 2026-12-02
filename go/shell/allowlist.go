// Package shell holds everything between the web view and the core library that does not need a
// window: the link allowlist, the asset handler with its security headers, the API service, the
// development HTTP bridge and the window-state file. It imports no GUI code, so it is unit tested
// headlessly.
package shell

import (
	"net/url"
	"slices"
)

// ExternalHostAllowlist lists the exact host names we may open in the system browser. Anything else
// is refused, even over https.
var ExternalHostAllowlist = []string{
	"github.com",
	"www.ncbi.nlm.nih.gov",
	"ftp.ncbi.nlm.nih.gov",
	"card.mcmaster.ca",
	"doi.org",
	"www.unicode.org",
}

// Reasons returned in an OpenExternalResult.
const (
	ReasonInvalidURL = "invalid-url"
	ReasonNotAllowed = "not-allowed"
	ReasonOpenFailed = "open-failed"
)

// ExternalCheck is the verdict of CheckExternalURL.
type ExternalCheck struct {
	OK      bool
	URL     string
	Reason  string
	Message string
}

// CheckExternalURL decides whether a string is an https URL on an allowlisted host (no credentials,
// no custom port).
func CheckExternalURL(raw string) ExternalCheck {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ExternalCheck{Reason: ReasonInvalidURL, Message: "Not a valid URL."}
	}
	if u.Scheme != "https" {
		return ExternalCheck{Reason: ReasonNotAllowed, Message: "Only https links can be opened."}
	}
	if u.User != nil || u.Port() != "" {
		return ExternalCheck{Reason: ReasonNotAllowed, Message: "Links with credentials or ports are blocked."}
	}
	if !slices.Contains(ExternalHostAllowlist, u.Hostname()) {
		return ExternalCheck{Reason: ReasonNotAllowed, Message: u.Hostname() + " is not on the allowed list."}
	}
	return ExternalCheck{OK: true, URL: u.String()}
}
