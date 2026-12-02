package shell

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"reflect"
	"slices"
	"strings"
)

// Dispatch calls one allowlisted Api method with JSON arguments. It is the HTTP twin of the Wails
// bindings, so the same page code runs in headless Chrome during tests (see cmd/devserver).
func Dispatch(a *Api, method string, args []json.RawMessage) (any, error) {
	if !slices.Contains(Methods, method) {
		return nil, fmt.Errorf("%w: unknown method %q", errBadCall, method)
	}
	m := reflect.ValueOf(a).MethodByName(method)
	if !m.IsValid() {
		return nil, fmt.Errorf("%w: unknown method %q", errBadCall, method)
	}
	mt := m.Type()
	if len(args) != mt.NumIn() {
		return nil, fmt.Errorf("%w: %s expects %d argument(s), got %d", errBadCall, method, mt.NumIn(), len(args))
	}
	in := make([]reflect.Value, mt.NumIn())
	for i := range in {
		p := reflect.New(mt.In(i))
		dec := json.NewDecoder(strings.NewReader(string(args[i])))
		dec.DisallowUnknownFields()
		if err := dec.Decode(p.Interface()); err != nil {
			return nil, fmt.Errorf("%w: %s: argument %d: %v", errBadCall, method, i+1, err)
		}
		in[i] = p.Elem()
	}
	out := m.Call(in)
	var result any
	for _, o := range out {
		if o.Type() == reflect.TypeOf((*error)(nil)).Elem() {
			if !o.IsNil() {
				return nil, o.Interface().(error)
			}
			continue
		}
		result = o.Interface()
	}
	return result, nil
}

const maxRequestBytes = 64 << 20

// APIHandler serves POST /api/<Method> with a JSON array of arguments. It is for the local test server
// only (never registered in the packaged app) and refuses requests whose Host or Origin is not loopback,
// which stops DNS-rebinding and cross-site pages from calling it.
func APIHandler(a *Api) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		SecurityHeaders(w.Header())
		fail := func(status int, msg string) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
		}
		if !isLoopbackHost(r.Host) {
			fail(http.StatusForbidden, "forbidden host")
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
			fail(http.StatusForbidden, "forbidden origin")
			return
		}
		if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, "/api/") {
			fail(http.StatusMethodNotAllowed, "POST /api/<method> only")
			return
		}
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			fail(http.StatusUnsupportedMediaType, "JSON only")
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBytes))
		if err != nil {
			fail(http.StatusRequestEntityTooLarge, "request too large")
			return
		}
		var args []json.RawMessage
		if len(body) > 0 {
			if err := json.Unmarshal(body, &args); err != nil {
				fail(http.StatusBadRequest, "body must be a JSON array of arguments")
				return
			}
		}
		res, err := Dispatch(a, strings.TrimPrefix(r.URL.Path, "/api/"), args)
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, errBadCall) {
				status = http.StatusBadRequest
			}
			fail(status, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(res)
	})
}

var errBadCall = errors.New("bad call")

func isLoopbackHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	return host == "localhost" || host == "127.0.0.1" || host == "[::1]" || host == "::1"
}
