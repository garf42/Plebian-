#!/usr/bin/env python3
"""D38, D43 (n.proof): check.py's check_kill_test_names reports every kill_test that names
nothing, on a plan and repository built here: a Test* no file defines, a Test* in another
file than the one named before it, a path not in the repository, an assertion id of another
scenario, a single-word id no scenario has, a quoted name no file under app/ holds; and a
line naming only what exists passes. Run: python3 -I build/scripts/test_check.py"""
import importlib.util
import re
import sys
import tempfile
from pathlib import Path

spec = importlib.util.spec_from_file_location("check", Path(__file__).with_name("check.py"))
check = importlib.util.module_from_spec(spec)
spec.loader.exec_module(check)

FILES = {
    "tests/x/x_test.go": "package x\n\nfunc TestReal(t *testing.T) {}\n",
    "tests/y/y_test.go": "package y\n\nfunc TestOther(t *testing.T) {}\n",
    "app/test/a_test.dart": "void main() { testWidgets('a real check', (t) async {}); }\n",
    "tests/demons/n.x-D1.patch": "",
}
# (where, kill_test, what the report must name); None: nothing may be reported
CASES = [
    ("D1", "tests/x/x_test.go TestMissing", "TestMissing"),
    ("D2", "tests/x/x_test.go TestOther", "TestOther"),
    ("D3", "tests/x/x_test.go TestReal (tests/demons/n.x-D9.patch)", "n.x-D9.patch"),
    ("D4", "tests/x A17 deployed", "A17 deployed"),
    ("D5", "tests/x A20 deploye", "A20 deploye"),
    ("D6", 'app/test/a_test.dart "a check nobody wrote"', "a check nobody wrote"),
    ("D7", "tests/x/x_test.go TestReal; tests/y TestOther; tests/x A20 deployed, rolled_back; "
           'tests/x A05 words_heard; app/test/a_test.dart "a real check" (tests/demons/n.x-D1.patch)', None),
]
ASSERTIONS = {("A17", "page_byte_identical"), ("A20", "deployed"), ("A20", "rolled_back"), ("*", "words_heard")}

with tempfile.TemporaryDirectory() as d:
    repo = Path(d)
    for name, text in FILES.items():
        (repo / name).parent.mkdir(parents=True, exist_ok=True)
        (repo / name).write_text(text)
    nodes = repo / "build" / "nodes"
    nodes.mkdir(parents=True)
    (nodes / "n.x.md").write_text("## demons\n" + "".join(
        f"- {w}: a demon\n  kill_test: {k}\n  negative_check: pending\n" for w, k, _ in CASES))
    errors = []
    check.check_kill_test_names(nodes, repo, ASSERTIONS, errors)

bad = []
for w, _, name in CASES:
    mine = [e for e in errors if e.startswith(f"n.x/{w}:")]
    if name is None and mine:
        bad.append(f"{w} names only what exists, yet: {mine}")
    if name is not None and not any(name in e for e in mine):
        bad.append(f"{w}'s kill_test names {name}, which does not exist, and nothing said so (said: {mine})")

# D46 (n.proof): a seam's driver naming a Go test no file defines is reported; one naming
# what exists, a family by its trailing * among them, is not.
SEAMS = [
    ({"seam": "n.a->n.b", "driver": "tests/x (TestGone and kill tests); tests/x/x_test.go TestReal"}, "TestGone"),
    ({"seam": "n.b->n.c", "driver": "tests/x/x_test.go TestReal; tests/y TestOth*; acceptance A05"}, None),
    ({"seam": "n.c->n.d", "driver": "tests/y TestNone*"}, "TestNone*"),
]
with tempfile.TemporaryDirectory() as d:
    repo = Path(d)
    for name, text in FILES.items():
        (repo / name).parent.mkdir(parents=True, exist_ok=True)
        (repo / name).write_text(text)
    seam_errors = []
    check.check_seam_drivers([r for r, _ in SEAMS], repo, seam_errors)
for r, name in SEAMS:
    mine = [e for e in seam_errors if e.startswith(f"seam {r['seam']}:")]
    if name is None and mine:
        bad.append(f"{r['seam']}'s driver names only what exists, yet: {mine}")
    if name is not None and not any(f"names {name}," in e for e in mine):
        bad.append(f"{r['seam']}'s driver names {name}, which does not exist, and nothing said so (said: {mine})")
# D51 (n.proof): a test of tests/acceptance that no shard or -run pattern of server.yml reaches
# is reported; one a shard matches whole or the pi job's -test.run names is not, and neither
# is TestMain nor a test a shard matches only in part.
WF = ("jobs:\n  acceptance:\n    strategy:\n      matrix:\n        shard: ['TestA0[1-4]|TestSites', 'TestB']\n"
      "    steps:\n      - run: go test -run '^(${{ matrix.shard }})$' ./...\n"
      "  pi:\n    steps:\n      - run: /acceptance.test -test.run '^(TestOwnerPath|TestA01)$' -test.v\n")
ACC = {"TestA01": None, "TestSites": None, "TestOwnerPath": None, "TestB": None, "TestMain": None,
       "TestSitesKeyedBySite": "TestSitesKeyedBySite", "TestA05": "TestA05", "TestBB": "TestBB"}
with tempfile.TemporaryDirectory() as d:
    repo = Path(d)
    (repo / ".github" / "workflows").mkdir(parents=True)
    (repo / ".github" / "workflows" / "server.yml").write_text(WF)
    (repo / "tests" / "acceptance").mkdir(parents=True)
    (repo / "tests" / "acceptance" / "x_test.go").write_text(
        "package acceptance\n\n" + "".join(f"func {t}(t *testing.T) {{}}\n" for t in ACC))
    run_errors = []
    check.check_acceptance_runs(repo, run_errors)
for t, name in ACC.items():
    mine = [e for e in run_errors if e.split(": ")[0].endswith(f" {t}")]
    if name is None and mine:
        bad.append(f"{t} is run by server.yml, yet: {mine}")
    if name is not None and not mine:
        bad.append(f"{t} is run by no pattern of server.yml, and nothing said so (said: {run_errors})")
# D51: a repository whose server.yml is not there is reported, never read as one whose tests all run.
with tempfile.TemporaryDirectory() as d:
    (Path(d) / "tests" / "acceptance").mkdir(parents=True)
    (Path(d) / "tests" / "acceptance" / "x_test.go").write_text("package acceptance\n\nfunc TestA01(t *testing.T) {}\n")
    run_errors = []
    check.check_acceptance_runs(Path(d), run_errors)
if not any("server.yml or tests/acceptance cannot be read" in e for e in run_errors):
    bad.append(f"a repository without server.yml: wanted 'cannot be read', said {run_errors}")
# D53: release.yml's check of the cited run runs with --sha "$SHA"; without it, or without
# release.yml, the run's event, head commit and gate jobs are never read.
STEP = '      - run: |\n          notes=()\n          python3 -I tests/acceptance/status.py check README.md "${notes[@]}"%s\n'
for name, text, want in (("with --sha", STEP % ' --sha "$SHA"', None), ("without --sha", STEP % "", "--sha"),
                         ("not there", None, "release.yml cannot be read")):
    with tempfile.TemporaryDirectory() as d:
        (Path(d) / ".github" / "workflows").mkdir(parents=True)
        if text is not None:
            (Path(d) / ".github" / "workflows" / "release.yml").write_text(text)
        rel_errors = []
        check.check_release_sha(Path(d), rel_errors)
    if (want is None) != (not rel_errors) or (want and not any(want in e for e in rel_errors)):
        bad.append(f"release.yml {name}: wanted {want or 'nothing'}, said {rel_errors}")
# D54: server.yml's Release gate fails the server job: its run is the gate command alone under
# if: always(), and no key that lets a failing step leave the job green (continue-on-error,
# shell, defaults, env, working-directory, ...) is on the workflow, the server job or its steps.
# Mutants of the real file.
SERVER = (Path(__file__).resolve().parents[2] / ".github" / "workflows" / "server.yml").read_text()
GATE_STEP = "        run: " + check.GATE_RUN + "\n"
GATE_IF = "        if: always()\n" + GATE_STEP
AGREE = "      - name: Both runs agree per assertion\n"
JOB = "  server:\n    needs: acceptance\n    if: always()\n"
TEE = "| tee results.txt; exit"
for name, text, want in (
        ("as it stands", SERVER, None),
        ("with || true", SERVER.replace(GATE_STEP, GATE_STEP[:-1] + " || true\n"), "alone"),
        ("with the gate on a second line", SERVER.replace(GATE_STEP, "        run: |\n          " + check.GATE_RUN + "\n          true\n"), "alone"),
        ("gate with continue-on-error", SERVER.replace(GATE_STEP, GATE_STEP + "        continue-on-error: true\n"), "continue-on-error"),
        ("agree step with continue-on-error", SERVER.replace(AGREE, AGREE + "        continue-on-error: true\n"), "continue-on-error"),
        ("gate step deleted", re.sub(r"      - name: Release gate.*\n(?:        .*\n)*", "", SERVER), "alone"),
        ("gate with if: false", SERVER.replace(GATE_IF, GATE_IF.replace("always()", "false")), "alone"),
        ("gate with if: failure()", SERVER.replace(GATE_IF, GATE_IF.replace("always()", "failure()")), "alone"),
        ("gate with a second if", SERVER.replace(GATE_IF, GATE_IF + "        if: false\n"), "alone"),
        ("gate run continued on the next line", SERVER.replace(GATE_STEP, GATE_STEP + "          || true\n"), "alone"),
        ("gate's if behind a U+2028 on its run line", SERVER.replace(GATE_IF, GATE_STEP[:-1] + "\u2028        if: always()\n"), "alone"),
        ("gate as a flow mapping", SERVER.replace(GATE_IF, "        if: always()\n      - {run: " + check.GATE_RUN + ", continue-on-error: true}\n"), "alone"),
        ("gate moved to the plan job", re.sub(r"      - name: Release gate.*\n(?:        .*\n)*", "", SERVER).replace(
            "      - run: python3 -I tests/acceptance/test_first_red.py\n", "      - run: python3 -I tests/acceptance/test_first_red.py\n      - run: " + check.GATE_RUN + "\n"), "alone"),
        ("a decoy gate in a job-level block, the gate || true", SERVER.replace(JOB, JOB + "    concurrency: |\n      - if: always()\n        run: " + check.GATE_RUN + "\n").replace(
            GATE_STEP, GATE_STEP[:-1] + " || true\n"), "alone"),
        ("a decoy gate in a job-level block after the steps, the gate || true", SERVER.replace(GATE_STEP, GATE_STEP[:-1] + " || true\n") + (
            "    outputs: |\n      - if: always()\n        run: " + check.GATE_RUN + "\n"), "alone"),
        ("agree step with a quoted continue-on-error", SERVER.replace(AGREE, AGREE + '        "continue-on-error": true\n'), "continue-on-error"),
        ("agree step with continue-on-error, results.txt unspelled", SERVER.replace(AGREE, AGREE + "        continue-on-error: true\n").replace(TEE, "| tee $f.txt; exit"), "continue-on-error"),
        ("job with continue-on-error", SERVER.replace(JOB, JOB + "    continue-on-error: ${{ matrix.arch == 'arm64' }}\n"), "continue-on-error"),
        ("job with if: false", SERVER.replace(JOB, JOB.replace("always()", "false")), "always()"),
        ("job without if", SERVER.replace(JOB, JOB.replace("    if: always()\n", "")), "always()"),
        ("gate with shell", SERVER.replace(GATE_IF, "        shell: sh -c 'exit 0' {0}\n" + GATE_IF), "shell"),
        ("job with defaults", SERVER.replace(JOB, JOB + "    defaults:\n      run:\n        shell: sh -c 'exit 0' {0}\n"), "defaults"),
        ("workflow with defaults", SERVER.replace("\njobs:\n", "\ndefaults:\n  run:\n    shell: sh -c 'exit 0' {0}\n\njobs:\n"), "defaults"),
        ("gate with working-directory", SERVER.replace(GATE_IF, "        working-directory: /tmp\n" + GATE_IF), "working-directory"),
        ("gate with timeout-minutes", SERVER.replace(GATE_IF, "        timeout-minutes: 0\n" + GATE_IF), "timeout-minutes"),
        ("workflow with env", SERVER.replace("\njobs:\n", "\nenv:\n  BASH_ENV: /tmp/exit0\n\njobs:\n"), "has `env`"),
        ("gate with env", SERVER.replace(GATE_IF, "        env:\n          BASH_ENV: /tmp/exit0\n" + GATE_IF), "has `env`"),
        ("job with env", SERVER.replace(JOB, JOB + "    env:\n      BASH_ENV: /tmp/exit0\n"), "has `env`"),
        ("job with timeout-minutes", SERVER.replace(JOB, JOB + "    timeout-minutes: 0\n"), "timeout-minutes"),
        ("job with container", SERVER.replace(JOB, JOB + "    container: busybox\n"), "has `container`"),
        ("job with continue-on-error after its steps", SERVER + "    continue-on-error: true\n", "has `continue-on-error`"),
        ("not there", None, "server.yml cannot be read")):
    if text is not None and text == SERVER and name != "as it stands":
        bad.append(f"server.yml {name}: the mutant changed nothing")
    with tempfile.TemporaryDirectory() as d:
        (Path(d) / ".github" / "workflows").mkdir(parents=True)
        if text is not None:
            (Path(d) / ".github" / "workflows" / "server.yml").write_text(text)
        gate_errors = []
        check.check_release_gate(Path(d), gate_errors)
    if (want is None) != (not gate_errors) or (want and not any(want in e for e in gate_errors)):
        bad.append(f"server.yml {name}: wanted {want or 'nothing'}, said {gate_errors}")
# D62: demons.yml's demon job runs the kill test green without the demon before installing it,
# so a red with the demon is the demon's. Mutants of the real file.
DEMONS = (Path(__file__).resolve().parents[2] / ".github" / "workflows" / "demons.yml").read_text()
CONTROL = "      - name: The kill test without the demon (must pass, or a red with it proves nothing)\n        run: " + check.KILL_PASS + "\n"
INSTALL = '      - name: Install the demon\n        run: git apply "tests/demons/${{ matrix.demon }}.patch" && git diff --stat\n'
RED = "      - name: The kill test with the demon (must fail)\n        run: " + check.KILL_FAIL + "\n"
for name, text, want in (
        ("as it stands", DEMONS, None),
        ("control removed", DEMONS.replace(CONTROL, ""), "before the demon's install"),
        ("control after the install", DEMONS.replace(CONTROL, "").replace(INSTALL, INSTALL + CONTROL), "before the demon's install"),
        ("control after the red", DEMONS.replace(CONTROL, "").replace(RED, RED + CONTROL), "before the demon's install"),
        ("control || true", DEMONS.replace(CONTROL, CONTROL[:-1] + " || true\n"), "before the demon's install"),
        ("control with continue-on-error", DEMONS.replace(CONTROL, CONTROL + "        continue-on-error: true\n"), "before the demon's install"),
        ("control with if: false", DEMONS.replace(CONTROL, CONTROL + "        if: false\n"), "before the demon's install"),
        ("control continued on a second line", DEMONS.replace(CONTROL, CONTROL + "          true\n"), "before the demon's install"),
        ("demon installed in an earlier step", DEMONS.replace("      - name: Host packages\n        run: ", '      - name: Host packages\n        run: git apply "tests/demons/${{ matrix.demon }}.patch"; '), "before the demon's install"),
        ("red removed", DEMONS.replace(RED, ""), "after the demon's install"),
        ("red before the install", DEMONS.replace(RED, "").replace(INSTALL, RED + INSTALL), "after the demon's install"),
        ("job with continue-on-error", DEMONS.replace("    timeout-minutes: 40\n", "    timeout-minutes: 40\n    continue-on-error: true\n", 1), "continue-on-error"),
        # D66, D67: a job `if:` skips every row; defaults or a shell that runs nothing, BASH_ENV,
        # or the demon installed by `patch` before the control: each could pass the job unread.
        ("job with if: false", DEMONS.replace("    timeout-minutes: 40\n", "    timeout-minutes: 40\n    if: false\n", 1), "the demon job has `if`"),
        ("workflow with defaults", DEMONS.replace("\njobs:\n", "\ndefaults:\n  run:\n    shell: true {0}\njobs:\n", 1), "the workflow has `defaults`"),
        ("job with defaults", DEMONS.replace("    timeout-minutes: 40\n", "    timeout-minutes: 40\n    defaults:\n      run:\n        shell: \"true {0}\"\n", 1), "the demon job has `defaults`"),
        ("job env with BASH_ENV", DEMONS.replace("      DEMON: ", "      BASH_ENV: tests/demons/exit0\n      DEMON: ", 1), "env has `BASH_ENV`"),
        ("a step with shell", DEMONS.replace("      - name: Host packages\n", "      - name: Host packages\n        shell: true {0}\n", 1), "has `shell`"),
        ("demon installed by patch in an earlier step", DEMONS.replace("      - name: Host packages\n        run: ", '      - name: Host packages\n        run: patch -p1 < "tests/demons/${{ matrix.demon }}.patch"; '), "before the demon's install"),
        ("not there", None, "demons.yml cannot be read")):
    if text is not None and text == DEMONS and name != "as it stands":
        bad.append(f"demons.yml {name}: the mutant changed nothing")
    with tempfile.TemporaryDirectory() as d:
        (Path(d) / ".github" / "workflows").mkdir(parents=True)
        if text is not None:
            (Path(d) / ".github" / "workflows" / "demons.yml").write_text(text)
        ctl_errors = []
        check.check_demons_control(Path(d), ctl_errors)
    if (want is None) != (not ctl_errors) or (want and not any(want in e for e in ctl_errors)):
        bad.append(f"demons.yml {name}: wanted {want or 'nothing'}, said {ctl_errors}")
# D54: check.py's main runs check_release_gate on this repository, or its red reaches no one.
import contextlib
import io
said, out = [], io.StringIO()
real, check.check_release_gate = check.check_release_gate, lambda repo, errors: (said.append(repo), errors.append("gate checked"))
with contextlib.redirect_stdout(out):
    check.main(["check.py", str(Path(__file__).resolve().parents[1])])
check.check_release_gate = real
if said != [Path(__file__).resolve().parents[2]] or "FAIL  gate checked" not in out.getvalue():
    bad.append(f"check.py's main: wanted check_release_gate run on this repository, said {said}")
# D62: and check_demons_control.
said, out = [], io.StringIO()
real, check.check_demons_control = check.check_demons_control, lambda repo, errors: (said.append(repo), errors.append("control checked"))
with contextlib.redirect_stdout(out):
    check.main(["check.py", str(Path(__file__).resolve().parents[1])])
check.check_demons_control = real
if said != [Path(__file__).resolve().parents[2]] or "FAIL  control checked" not in out.getvalue():
    bad.append(f"check.py's main: wanted check_demons_control run on this repository, said {said}")
if bad:
    sys.exit("test_check.py: " + "\n".join(bad))
print("ok")
