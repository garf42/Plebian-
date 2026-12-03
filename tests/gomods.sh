#!/usr/bin/env bash
# gomods.sh DIR...: fetches the modules the packages and tests of each Go module directory
# need, so the go commands a job runs after it fetch nothing more. A go list that fails (a
# fetch, or a package it cannot load: it does not say which) is tried again as the workflows'
# other downloads are (curl --retry 5: five more tries, waiting 1 s and doubling); after the
# last it exits 1, go's own words above its line. One zip the proxy cut short left a shard's run
# with no test in it, and the gate red on a green tree (server run 47203349797, n.proof D85).
# Its tries and waits: tests/acceptance/test_gomods.py.
set -u
for d in "$@"; do
  i=0
  until (cd "$d" && go list -deps -test ./... > /dev/null); do
    [ "$i" -eq 5 ] && { echo "gomods.sh: go list failed in $d, six tries" >&2; exit 1; }
    sleep $((1 << i))
    i=$((i + 1))
  done
done
