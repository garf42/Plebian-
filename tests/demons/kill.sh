#!/usr/bin/env bash
# kill.sh pass|fail: demons.yml's demon job runs it twice on one runner, `pass` before the
# demon is installed and `fail` after. Each time it builds the release artifact from the tree
# as it stands and runs the kill test $KILL_TEST in $KILL_DIR (./...). `pass` exits 0 only when
# that test ran and passed (a -run that matches nothing exits 0 with "no tests to run", which is
# no control); `fail` only when it ran and failed, its own `--- FAIL` line printed (a package
# that did not build exits 1 with no test run, D68). So a red with the demon is the demon's,
# never a red the runner shows without it (n.proof D62). The line it read, the kill test's own
# `--- PASS` or `--- FAIL`, is printed to the job log and the step summary, so a run's reader
# can quote it (D77). Its verdicts: TestKillVerdicts.
# A28's kill tests (TestA28, a subtest of it, TestNonVacuity/A28) update over v0.1.3's own
# release artifact: it is fetched first (tests/acceptance/v013.sh, from this repository's
# v0.1.3 release) into $RUNNER_TEMP/v013 and named to the test as PLEBIAN_V013_ARTIFACT; a
# fetch that fails stops the run, since without it A28 cannot run at all.
# Reads DEMON, KILL_TEST, KILL_DIR and the runner's GITHUB_WORKSPACE, GITHUB_SHA, RUNNER_TEMP,
# GITHUB_STEP_SUMMARY (and for A28 GITHUB_REPOSITORY, GITHUB_SERVER_URL).
set -u
want=$1
cd "$GITHUB_WORKSPACE" || exit 1
rm -rf dist && mkdir -p dist/plebian/bin dist/plebian/lib || exit 1
{
  (cd tests/fixtures && go build -o "$GITHUB_WORKSPACE/dist/fixture" ./cmd/fixture) &&
  CGO_ENABLED=1 go build -trimpath -ldflags "-s -w -X plebian/server/api.Commit=${GITHUB_SHA} -X plebian/server/api.Version=demon -extldflags '-Wl,-rpath,\$ORIGIN/../lib'" -o dist/plebian/bin/plebian ./server/cmd/plebian &&
  cp "$(go env GOMODCACHE)"/github.com/k2-fsa/sherpa-onnx-go-linux@*/lib/$(uname -m)-unknown-linux-gnu/*.so dist/plebian/lib/ &&
  chmod 644 dist/plebian/lib/*.so &&
  cp "$(command -v bwrap)" dist/plebian/bin/bwrap &&
  cp "$RUNNER_TEMP/restic" dist/plebian/bin/restic &&
  cp LICENSE NOTICE.md dist/plebian/ &&
  tar -C dist -czf dist/plebian-linux-amd64.tar.gz plebian &&
  (cd dist && sha256sum plebian-linux-amd64.tar.gz > plebian-linux-amd64.tar.gz.sha256)
} || { echo "the release artifact did not build ($want)"; exit 1; }
case "$KILL_TEST" in
TestA28 | TestA28/* | TestNonVacuity/A28)
  v013=$(tests/acceptance/v013.sh "$RUNNER_TEMP/v013") || { echo "v0.1.3's release artifact did not fetch ($want)"; exit 1; }
  export PLEBIAN_V013_ARTIFACT="$v013" ;;
esac
log="$GITHUB_WORKSPACE/run-$want.log"
(cd "$KILL_DIR" && PLEBIAN_ARTIFACT="$GITHUB_WORKSPACE/dist/plebian-linux-amd64.tar.gz" PLEBIAN_COMMIT="$GITHUB_SHA" \
  FIXTURE_BIN="$GITHUB_WORKSPACE/dist/fixture" PLEBIAN_SPEECH_FROM="$RUNNER_TEMP/speech" \
  go test -count=1 -v -timeout 35m -run "^$KILL_TEST\$" ./...) > "$log" 2>&1
code=$?
echo "## $DEMON → $KILL_TEST ($want)" >> "$GITHUB_STEP_SUMMARY"
grep '"pass":false' "$log" | tee -a "$GITHUB_STEP_SUMMARY"
# every line a Go file printed, a helper's fatal included (harness.go, scenarios.go), so a
# scenario that stops before its assertions print still shows the line it stopped at
grep -E '^\s+([a-z_]+|\w+\.go:[0-9]+): ' "$log" | head -20
if [ "$want" = pass ]; then
  # go test -v prints a subtest's result indented under its parent's
  if [ $code -eq 0 ] && line=$(grep -m1 -E -- "^\s*--- PASS: $KILL_TEST \(" "$log"); then
    echo "$line" | tee -a "$GITHUB_STEP_SUMMARY"
    echo "green without the demon, as it must be"; exit 0
  fi
  tail -5 "$log"
  echo "the kill test is not seen green without the demon (exit $code, no '--- PASS: $KILL_TEST' line or a failure): a red with the demon would prove nothing"
  exit 1
fi
if [ $code -eq 0 ]; then echo "the kill test passed with the demon installed"; exit 1; fi
# the kill test's own FAIL line: a build failure (no test ran) or another test's red is no kill
if ! line=$(grep -m1 -E -- "^\s*--- FAIL: $KILL_TEST \(" "$log"); then
  tail -5 "$log"
  echo "the kill test is not seen red with the demon (exit $code, no '--- FAIL: $KILL_TEST' line): a build failure or another test's red is not its kill"
  exit 1
fi
echo "$line" | tee -a "$GITHUB_STEP_SUMMARY"
echo "red, as it must be (exit $code)"
