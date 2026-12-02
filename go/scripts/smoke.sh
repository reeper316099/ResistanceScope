#!/bin/sh
# Starts a built app with a hidden window and checks, from the app's own log, that the embedded data loaded
# through the Go bindings and that the page's strict content-security policy blocked inline script and eval.
# usage: smoke.sh <path to the app binary>
set -u
bin="${1:?usage: smoke.sh <binary>}"
log="$(mktemp)"
RS_BACKGROUND=1 RS_METRICS=1 "$bin" > "$log" 2>&1 &
pid=$!
ok=0
for _ in $(seq 1 60); do
  if grep -q "rs-csp-eval" "$log" 2>/dev/null; then ok=1; break; fi
  kill -0 "$pid" 2>/dev/null || break
  sleep 1
done
kill "$pid" 2>/dev/null
wait "$pid" 2>/dev/null
cat "$log" | cut -c1-80
if [ "$ok" != 1 ]; then echo "SMOKE FAILED: the page never reported its self-check" >&2; exit 1; fi
for want in rs-shell-ready rs-data-ok rs-csp-inline-blocked rs-csp-eval-blocked; do
  grep -q "name=$want " "$log" || { echo "SMOKE FAILED: missing $want" >&2; exit 1; }
done
if grep -q "RAN" "$log"; then echo "SMOKE FAILED: the content-security policy let something run" >&2; exit 1; fi
echo "smoke test passed"
