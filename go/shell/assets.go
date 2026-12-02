package shell

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// CSP is the Content-Security-Policy sent with every page and file: only our own files, no inline
// script or style, no network, no frames, no forms.
const CSP = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; " +
	"connect-src 'self'; base-uri 'none'; form-action 'none'; object-src 'none'; frame-ancestors 'none'"

// servedTypes are the only file types the asset handler serves (anything else is a 403).
var servedTypes = map[string]string{
	".html":  "text/html; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".svg":   "image/svg+xml",
	".png":   "image/png",
	".woff2": "font/woff2",
	".json":  "application/json; charset=utf-8",
}

// SecurityHeaders sets the headers every response carries.
func SecurityHeaders(h http.Header) {
	h.Set("Content-Security-Policy", CSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
}

// AssetHandler serves the embedded front end read-only. It refuses anything but GET/HEAD, path
// traversal, dotfiles and unknown file types. The data files are NOT served here: the page gets data
// only through the API, which validates it.
func AssetHandler(root fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		SecurityHeaders(w.Header())
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name, status := resolve(r.URL.EscapedPath())
		if status != 0 {
			http.Error(w, "Request refused", status)
			return
		}
		ctype, ok := servedTypes[strings.ToLower(path.Ext(name))]
		if !ok {
			http.Error(w, "Request refused", http.StatusForbidden)
			return
		}
		b, err := fs.ReadFile(root, name)
		if err != nil {
			http.Error(w, "Not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", ctype)
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = w.Write(b)
		}
	})
}

// resolve turns a request path into a safe, relative file name, or returns an HTTP status to refuse with.
func resolve(escaped string) (string, int) {
	// Decode ourselves so %2f, %5c and %00 are visible to the checks below.
	p, err := unescape(escaped)
	if err != nil {
		return "", http.StatusBadRequest
	}
	if strings.ContainsAny(p, "\x00\\") || strings.Contains(p, ":") {
		return "", http.StatusForbidden
	}
	if p == "" || p == "/" {
		p = "/index.html"
	}
	clean := path.Clean(p) // collapses ".." so it can never climb out of the root
	name := strings.TrimPrefix(clean, "/")
	for _, seg := range strings.Split(name, "/") {
		if strings.HasPrefix(seg, ".") {
			return "", http.StatusForbidden // dotfiles
		}
	}
	return name, 0
}

func unescape(s string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			b.WriteByte(s[i])
			continue
		}
		if i+2 >= len(s) {
			return "", errBadEscape
		}
		hi, ok1 := unhex(s[i+1])
		lo, ok2 := unhex(s[i+2])
		if !ok1 || !ok2 {
			return "", errBadEscape
		}
		b.WriteByte(hi<<4 | lo)
		i += 2
	}
	return b.String(), nil
}

type shellError string

func (e shellError) Error() string { return string(e) }

const errBadEscape = shellError("bad percent escape")

func unhex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}
