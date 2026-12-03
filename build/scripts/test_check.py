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
    "tests/x/w_test.go": "package x\n\nfunc TestWide(t *testing.T) {}\n",
    "tests/y/x_test.go": "package y\n\nfunc TestYx(t *testing.T) {}\n",
    "tests/x/x.go": "package x\n",
    "tests/x/sub/s_test.go": "package sub\n\nfunc TestSub(t *testing.T) {}\n",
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
    ("D8", "TestGoneBare", "TestGoneBare"),
    ("D9", "tests/x/x_test.go TestRe* (a kill test is one test: no family)", "TestRe"),
    ("D10", "tests/x/x_test.go TestRea", "TestRea"),
    ("D11", "tests/x/x_test.go Test_Gone", "Test_Gone"),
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

# D46, D84 (n.proof): a seam's driver, whatever its status, is read as a kill test is: a Go
# test no file defines, a path not in the repository, a test (or a family by its trailing *)
# that the path named before it does not hold is reported: a _test.go holds its own tests, a
# directory (or a glob, or a path through ..) its package's, any other path none; a test with
# no path before it is looked up in every _test.go; a path a .. leads out of the repository
# is not in it, whatever stands there. Known limit: only PROBE_PATH's form is a
# path, so in "app/test/a_test.dart, nothing.dart" nothing.dart is not read (n.app->n.proof
# named seam_stamps.dart so) and a test after it is held to a_test.dart, which holds none.
SEAMS = [
    ({"seam": "n.a->n.b", "driver": "tests/x (TestGone and kill tests); tests/x/x_test.go TestReal"}, "TestGone"),
    ({"seam": "n.b->n.c", "driver": "tests/x/x_test.go TestReal; tests/y TestOth*; acceptance A05"}, None),
    ({"seam": "n.c->n.d", "driver": "tests/y TestNone*"}, "TestNone*"),
    ({"seam": "n.d->n.e", "driver": "tests/z/z_test.go (the walk), tests/x/x_test.go TestReal"}, "tests/z/z_test.go"),
    ({"seam": "n.e->n.f", "driver": "tests/x/x_test.go TestReal, TestWide"}, "TestWide"),
    ({"seam": "n.f->n.g", "driver": "tests/x TestReal, TestWide; tests/x/w_test.go TestWide"}, None),
    ({"seam": "n.g->n.h", "driver": "tests/x/x_test.go TestOth*"}, "TestOth*"),
    ({"seam": "n.j->n.k", "driver": "tests/x TestReal, TestOther"}, "TestOther"),
    ({"seam": "n.h->n.i", "driver": "app/test/a_test.dart, nothing.dart TestOther"}, "TestOther"),
    ({"seam": "n.k->n.l", "driver": "acceptance A05, TestGoneBare"}, "TestGoneBare"),
    ({"seam": "n.l->n.m", "driver": "acceptance A05, TestWide"}, None),
    ({"seam": "n.m->n.n", "driver": "tests/x/x_test.go TestRea"}, "TestRea"),
    ({"seam": "n.n->n.o", "driver": "tests/x TestSub"}, "TestSub"),
    ({"seam": "n.o->n.p", "driver": "tests/y/x_test.go TestReal"}, "TestReal"),
    ({"seam": "n.p->n.q", "driver": "tests/x/*_test.go TestWide; tests/y/../x/x_test.go TestReal; tests/x/s*b TestSub"}, None),
    ({"seam": "n.q->n.r", "driver": "tests/x/x.go TestReal"}, "TestReal"),
    ({"seam": "n.r->n.s", "driver": "tests/x/x_test.go TestRealX*"}, "TestRealX*"),
    ({"seam": "n.s->n.t", "driver": "tests/x/x_test.go Test_Gone*"}, "Test_Gone*"),
    ({"seam": "n.t->n.u", "driver": "tests/../../out_test.go (a file beside the repository)"}, "tests/../../out_test.go"),
    ({"seam": "n.i->n.j", "status": "pending", "driver": "tests/y/y_test.go TestReal"}, "TestReal"),
]
with tempfile.TemporaryDirectory() as d:
    repo = Path(d) / "repo"
    for name, text in FILES.items():
        (repo / name).parent.mkdir(parents=True, exist_ok=True)
        (repo / name).write_text(text)
    (Path(d) / "out_test.go").write_text("package out\n")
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


def after_server_job(text, lines):
    """text with lines after the server job's last line, wherever the job stands among the jobs."""
    return re.sub(r"^(  server:\n(?:(?: {4}.*)?\n)*)", lambda m: m.group(1) + lines, text, count=1, flags=re.M)


for name, text, want in (
        ("as it stands", SERVER, None),
        ("with || true", SERVER.replace(GATE_STEP, GATE_STEP[:-1] + " || true\n"), "alone"),
        ("with the gate on a second line", SERVER.replace(GATE_STEP, "        run: |\n          " + check.GATE_RUN + "\n          true\n"), "alone"),
        ("gate with continue-on-error", SERVER.replace(GATE_STEP, GATE_STEP + "        continue-on-error: true\n"), "continue-on-error"),
        ("agree step with continue-on-error", SERVER.replace(AGREE, AGREE + "        continue-on-error: true\n"), "continue-on-error"),
        ("gate step deleted", re.sub(r"      - name: Release gate.*\n(?:        .*\n)*", "", SERVER), "alone"),
        ("gate with if: false", SERVER.replace(GATE_IF, GATE_IF.replace("always()", "false")), "alone"),
        ("gate with if: failure()", SERVER.replace(GATE_IF, GATE_IF.replace("always()", "failure()")), "alone"),
        ("gate with a second if", SERVER.replace(GATE_IF, GATE_IF + "        if: false\n"), "repeats the key `if`"),
        ("gate run continued on the next line", SERVER.replace(GATE_STEP, GATE_STEP + "          || true\n"), "continues the value of line"),
        ("gate's if behind a U+2028 on its run line", SERVER.replace(GATE_IF, GATE_STEP[:-1] + "\u2028        if: always()\n"), "holds '\\u2028'"),
        ("gate as a flow mapping", SERVER.replace(GATE_IF, "        if: always()\n      - {run: " + check.GATE_RUN + ", continue-on-error: true}\n"), "alone"),
        ("gate moved to the plan job", re.sub(r"      - name: Release gate.*\n(?:        .*\n)*", "", SERVER).replace(
            "      - run: python3 -I tests/acceptance/test_first_red.py\n", "      - run: python3 -I tests/acceptance/test_first_red.py\n      - run: " + check.GATE_RUN + "\n"), "alone"),
        ("a decoy gate in a job-level block, the gate || true", SERVER.replace(JOB, JOB + "    concurrency: |\n      - if: always()\n        run: " + check.GATE_RUN + "\n").replace(
            GATE_STEP, GATE_STEP[:-1] + " || true\n"), "alone"),
        ("a decoy gate in a job-level block after the steps, the gate || true", after_server_job(SERVER.replace(GATE_STEP, GATE_STEP[:-1] + " || true\n"),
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
        ("job with continue-on-error after its steps", after_server_job(SERVER, "    continue-on-error: true\n"), "has `continue-on-error`"),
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
ROOT = Path(__file__).resolve().parents[2]
DEMONS = (ROOT / ".github" / "workflows" / "demons.yml").read_text()
CONTROL = "      - name: The kill test without the demon (must pass, or a red with it proves nothing)\n        run: " + check.KILL_PASS + "\n"
INSTALL = '      - name: Install the demon\n        run: ' + check.KILL_INSTALL + '\n'
RED = "      - name: The kill test with the demon (must fail)\n        run: " + check.KILL_FAIL + "\n"
ENV = "    env:\n      DEMON: ${{ matrix.demon }}\n"
KD = "      KILL_DIR: ${{ matrix.dir || 'tests/acceptance' }}\n"
TIMEOUT = "    timeout-minutes: 40\n"
ROW = "          - {demon: n.ops-D1, scenario: TestA01}\n"
BASH_ENV = "      BASH_ENV: tests/demons/exit0\n"
CHECKOUT = "      - uses: actions/checkout@v7\n"
PREP = "      - name: Prepare\n"
KILL_SH_EDIT = "          sed -i 's/^want=$1$/want=$1; exit 0/' \"$GITHUB_WORKSPACE/tests/demons/kill.sh\"\n"
for name, text, want in (
        ("as it stands", DEMONS, None),
        ("control removed", DEMONS.replace(CONTROL, ""), "before the demon's install"),
        ("control after the install", DEMONS.replace(CONTROL, "").replace(INSTALL, INSTALL + CONTROL), "before the demon's install"),
        ("control after the red", DEMONS.replace(CONTROL, "").replace(RED, RED + CONTROL), "before the demon's install"),
        ("control || true", DEMONS.replace(CONTROL, CONTROL[:-1] + " || true\n"), "before the demon's install"),
        ("control with continue-on-error", DEMONS.replace(CONTROL, CONTROL + "        continue-on-error: true\n"), "before the demon's install"),
        ("control with if: false", DEMONS.replace(CONTROL, CONTROL + "        if: false\n"), "before the demon's install"),
        ("control continued on a second line", DEMONS.replace(CONTROL, CONTROL + "          true\n"), "continues the value of line"),
        ("demon installed in an earlier step", DEMONS.replace("      - name: Host packages\n        run: ", '      - name: Host packages\n        run: git apply "tests/demons/${{ matrix.demon }}.patch"; '), "not check.py's DEMON_PREFIX"),
        ("red removed", DEMONS.replace(RED, ""), "after the demon's install"),
        ("red before the install", DEMONS.replace(RED, "").replace(INSTALL, RED + INSTALL), "after the demon's install"),
        ("job with continue-on-error", DEMONS.replace(TIMEOUT, TIMEOUT + "    continue-on-error: true\n", 1), "continue-on-error"),
        # D66, D67: a job `if:` skips every row; defaults or a shell that runs nothing, BASH_ENV,
        # or the demon installed by `patch` before the control: each could pass the job unread.
        ("job with if: false", DEMONS.replace(TIMEOUT, TIMEOUT + "    if: false\n", 1), "the demon job has `if`"),
        ("workflow with defaults", DEMONS.replace("\njobs:\n", "\ndefaults:\n  run:\n    shell: true {0}\njobs:\n", 1), "the workflow has `defaults`"),
        ("job with defaults", DEMONS.replace(TIMEOUT, TIMEOUT + "    defaults:\n      run:\n        shell: \"true {0}\"\n", 1), "the demon job has `defaults`"),
        ("job env with BASH_ENV", DEMONS.replace("      DEMON: ", BASH_ENV + "      DEMON: ", 1), "env has `BASH_ENV`"),
        ("a step with shell", DEMONS.replace("      - name: Host packages\n", "      - name: Host packages\n        shell: true {0}\n", 1), "has `shell`"),
        ("demon installed by patch in an earlier step", DEMONS.replace("      - name: Host packages\n        run: ", '      - name: Host packages\n        run: patch -p1 < "tests/demons/${{ matrix.demon }}.patch"; '), "not check.py's DEMON_PREFIX"),
        # D76: the workflow-level env, a job's container or services, a job key after the steps.
        ("workflow with env", DEMONS.replace("\njobs:\n", "\nenv:\n  BASH_ENV: tests/demons/exit0\njobs:\n", 1), "the workflow has `env`"),
        ("job with container", DEMONS.replace(TIMEOUT, TIMEOUT + "    container: ubuntu:22.04\n", 1), "the demon job has `container`"),
        ("job with services", DEMONS.replace(TIMEOUT, TIMEOUT + "    services:\n      db:\n        image: busybox\n", 1), "the demon job has `services`"),
        ("job key after a step after the red", DEMONS.replace(RED, RED + "      - name: Summary\n        run: true\n    continue-on-error: true\n", 1), "the demon job has `continue-on-error`"),
        # D74: the env read however it is written, or refused.
        ("env: with a comment, then BASH_ENV", DEMONS.replace(ENV, "    env: # the matrix row\n      DEMON: ${{ matrix.demon }}\n" + BASH_ENV, 1), "env has `BASH_ENV`"),
        ("env as a flow mapping", DEMONS.replace(ENV, "    env: {DEMON: '${{ matrix.demon }}', BASH_ENV: tests/demons/exit0}\n", 1).replace(
            "      KILL_TEST: ${{ matrix.scenario }}\n" + KD, ""), "the demon job's env is no block"),
        ("env as a block scalar", DEMONS.replace(ENV, "    env: |\n      DEMON: ${{ matrix.demon }}\n", 1), "the demon job's env is no block"),
        ("env with a quoted key", DEMONS.replace(KD, KD + '      "BASH_ENV": tests/demons/exit0\n', 1), "no unquoted `key: value` line"),
        ("env with a merge key", DEMONS.replace(KD, KD + "      <<: {BASH_ENV: tests/demons/exit0}\n", 1), "no unquoted `key: value` line"),
        ("env from an anchor", DEMONS.replace("\njobs:\n", "\nx: &e\n  BASH_ENV: tests/demons/exit0\njobs:\n", 1).replace(ENV, "    env: *e\n", 1).replace(
            "      DEMON: ${{ matrix.demon }}\n      KILL_TEST: ${{ matrix.scenario }}\n" + KD, ""), "begins with a YAML indicator"),
        ("env with a tag", DEMONS.replace(ENV, "    env: !!map\n      DEMON: ${{ matrix.demon }}\n", 1), "begins with a YAML indicator"),
        ("env with a tab", DEMONS.replace(KD, KD + "      BASH_ENV:\ttests/demons/exit0\n", 1), "holds '\\t'"),
        ("CRLF line ends", DEMONS.replace("\n", "\r\n"), "holds '\\r'"),
        ("a BOM", "\ufeff" + DEMONS, "holds '\\ufeff'"),
        ("a NEL", DEMONS.replace(KD, KD[:-1] + "\x85" + BASH_ENV, 1), "holds '\\x85'"),
        ("a U+2029", DEMONS.replace(KD, KD[:-1] + "\u2029" + BASH_ENV, 1), "holds '\\u2029'"),
        ("a form feed", DEMONS.replace(KD, KD[:-1] + "\x0c" + BASH_ENV, 1), "holds '\\x0c'"),
        ("bytes that are no UTF-8", DEMONS.encode().replace(b"name: demons", b"name: demons\xff"), "can't decode"),
        ("a second document", DEMONS + "---\njobs:\n  demon:\n    env:\n" + BASH_ENV, "`---` is no unquoted"),
        ("env twice, the second with BASH_ENV", DEMONS.replace(TIMEOUT, TIMEOUT + "    env:\n" + BASH_ENV, 1), "repeats the key `env`"),
        ("env sets KILL_TEST to a pattern", DEMONS.replace("KILL_TEST: ${{ matrix.scenario }}", "KILL_TEST: ${{ matrix.scenario }}|TestA15", 1), "sets KILL_TEST"),
        ("env key deeper than its block", DEMONS.replace(KD, KD + "       BASH_ENV: tests/demons/exit0\n", 1), "continues the value of line"),
        ("env key shallower than its block", DEMONS.replace(KD, KD + "     BASH_ENV: tests/demons/exit0\n", 1), "deeper than its block, under no key"),
        # D75: the steps from the control on are the three, each read however it is written.
        ("a step between the control and the install", DEMONS.replace(INSTALL, "      - name: Edit\n        run: sed -i s/x/y/ tests/acceptance/a02_test.go\n" + INSTALL, 1), "step after the control is not"),
        ("a step between the install and the red", DEMONS.replace(RED, '      - name: Env\n        run: echo X=1 >> "$GITHUB_ENV"\n' + RED, 1), "right after the demon's install"),
        ("install with a second command", DEMONS.replace(INSTALL, INSTALL[:-1] + " && sed -i s/x/y/ tests/acceptance/a02_test.go\n", 1), "step after the control is not"),
        ("a step as a flow mapping", DEMONS.replace(CONTROL, "      - {name: c, run: " + check.KILL_PASS + "}\n", 1), "step 7 is no block"),
        ("control item with its keys on deeper lines", DEMONS.replace(CONTROL, "      -\n          name: c\n          run: " + check.KILL_PASS + "\n          continue-on-error: true\n", 1), "has `continue-on-error`"),
        ("a key among the steps' items", DEMONS.replace(RED, RED + "      continue-on-error: true\n", 1), "no `- ` item"),
        ("a step with env", DEMONS.replace(RED, RED + "        env:\n          BASH_ENV: tests/demons/exit0\n", 1), "has `env`"),
        ("a step with working-directory", DEMONS.replace(RED, RED + "        working-directory: tests\n", 1), "has `working-directory`"),
        # D80: the steps before the control are DEMON_PREFIX as written, none after the red.
        ("kill.sh edited right before the control", DEMONS.replace(CONTROL, PREP + "        run: sed -i 's/^want=$1$/want=$1; exit 0/' tests/demons/kill.sh\n" + CONTROL, 1), "step after DEMON_PREFIX is not"),
        ("kill.sh edited after the checkout", DEMONS.replace(CHECKOUT, CHECKOUT + PREP + "        run: sed -i 's/exit 1/exit 0/' tests/demons/kill.sh\n", 1), "not check.py's DEMON_PREFIX"),
        ("a test edited after the checkout", DEMONS.replace(CHECKOUT, CHECKOUT + PREP + "        run: sed -i 's/t.Fatal/t.Log/' tests/acceptance/a02_test.go\n", 1), "not check.py's DEMON_PREFIX"),
        ("GITHUB_ENV written after the checkout", DEMONS.replace(CHECKOUT, CHECKOUT + PREP + '        run: echo "BASH_ENV=tests/demons/exit0" >> "$GITHUB_ENV"\n', 1), "not check.py's DEMON_PREFIX"),
        ("GITHUB_PATH written after the checkout", DEMONS.replace(CHECKOUT, CHECKOUT + PREP + '        run: echo "$GITHUB_WORKSPACE/fake" >> "$GITHUB_PATH"\n', 1), "not check.py's DEMON_PREFIX"),
        ("a local action after the checkout", DEMONS.replace(CHECKOUT, CHECKOUT + "      - uses: ./.github/actions/prep\n", 1), "not check.py's DEMON_PREFIX"),
        ("a docker action after the checkout", DEMONS.replace(CHECKOUT, CHECKOUT + "      - uses: docker://alpine:3.20\n        with:\n          args: true\n", 1), "not check.py's DEMON_PREFIX"),
        ("the checkout at another ref", DEMONS.replace(CHECKOUT, CHECKOUT + "        with:\n          ref: 7ebd236\n", 1), "not check.py's DEMON_PREFIX"),
        ("the demon installed by git am", DEMONS.replace(CHECKOUT, CHECKOUT + PREP + '        run: git am "tests/demons/${{ matrix.demon }}.mbox"\n', 1), "not check.py's DEMON_PREFIX"),
        ("a step after the red", DEMONS.replace(RED, RED + "      - name: after\n        run: true\n", 1), "right after the demon's install, its last"),
        # D82: each DEMON_PREFIX step edited in place (indices 0 and 2 above: the checkout's ref, the host packages' run).
        ("setup-go's with changed", DEMONS.replace("          go-version-file: go.mod\n", "          go-version: stable\n", 1), "not check.py's DEMON_PREFIX"),
        ("the speech cache restored over tests/demons", DEMONS.replace("          path: ${{ runner.temp }}/speech\n", "          path: ${{ github.workspace }}/tests/demons\n", 1), "not check.py's DEMON_PREFIX"),
        ("kill.sh edited in the speech fetch's run", DEMONS.replace('          for f in *.tar.bz2; do tar -xjf "$f"; done\n', '          for f in *.tar.bz2; do tar -xjf "$f"; done\n' + KILL_SH_EDIT, 1), "not check.py's DEMON_PREFIX"),
        ("kill.sh edited in restic's run", DEMONS.replace("chmod 755 restic\n", "chmod 755 restic\n" + KILL_SH_EDIT, 1), "not check.py's DEMON_PREFIX"),
        # D81: no job but demon and firmware, so no demon is installed where no control stands.
        ("a second job installing a demon", DEMONS + "  demon2:\n    runs-on: ubuntu-22.04\n    steps:\n      - run: git apply tests/demons/n.proof-D7.patch\n", "the jobs has `demon2`"),
        # D75: the matrix's rows hold a demon that exists, a test name, a directory.
        ("a row whose scenario is a pattern", DEMONS.replace(ROW, "          - {demon: n.ops-D1, scenario: 'TestA02|TestA1.'}\n", 1), "is no `{demon"),
        ("a row whose scenario is an unquoted pattern", DEMONS.replace(ROW, "          - {demon: n.ops-D1, scenario: TestA02|TestA1.}\n", 1), "is no `{demon"),
        # D83: each character of Go's regexp syntax, in the test and in the subtest; [ ] { } are refused by narrow_yaml first.
        *((f"a row whose scenario holds {sc}", DEMONS.replace(ROW, "          - {demon: n.ops-D1, scenario: %s}\n" % sc, 1), "is no `{demon")
          for c in "|.*?+()^$\\" for sc in (f"TestA0{c}1", f"TestNonVacuity/A1{c}")),
        ("a row whose scenario holds a class", DEMONS.replace(ROW, "          - {demon: n.ops-D1, scenario: TestA[0]1}\n", 1), "no quoted scalar or flow collection closed"),
        ("a row with a fourth key", DEMONS.replace(ROW, "          - {demon: n.ops-D1, scenario: TestA01, timeout: 1}\n", 1), "is no `{demon"),
        ("a row whose dir climbs out", DEMONS.replace(ROW, "          - {demon: n.ops-D1, scenario: TestA01, dir: ../x}\n", 1), "is no `{demon"),
        ("a row whose patch does not exist", DEMONS.replace(ROW, "          - {demon: n.ops-D9999, scenario: TestA01}\n", 1), "which does not exist"),
        ("a row whose dir does not exist", DEMONS.replace(ROW, "          - {demon: n.ops-D1, scenario: TestA01, dir: tests/nowhere}\n", 1), "the directory tests/nowhere"),
        ("a row with an alias", DEMONS.replace(ROW, "          - {demon: *d, scenario: TestA01}\n", 1), "no quoted scalar or flow collection closed"),
        ("a matrix with another key", DEMONS.replace("        include:\n", "        scenario: [TestA15]\n        include:\n", 1), "matrix has `scenario`"),
        ("a strategy with another key", DEMONS.replace("      fail-fast: false\n      matrix:\n        include:\n", "      fail-fast: false\n      max-parallel: 1\n      matrix:\n        include:\n", 1), "strategy has `max-parallel`"),
        ("a matrix with no rows", re.sub(r"(        include:\n)(?:          - .*\n)+", r"\1", DEMONS, count=1), "no list of rows"),
        ("no demon job", DEMONS.replace("  demon:\n", "  demon0:\n", 1), "the demon job is no block"),
        ("not there", None, "demons.yml cannot be read")):
    if text is not None and text == DEMONS and name != "as it stands":
        bad.append(f"demons.yml {name}: the mutant changed nothing")
    with tempfile.TemporaryDirectory() as d:
        (Path(d) / ".github" / "workflows").mkdir(parents=True)
        (Path(d) / "tests").symlink_to(ROOT / "tests")  # the patches and directories the rows name
        if text is not None:
            (Path(d) / ".github" / "workflows" / "demons.yml").write_bytes(text if isinstance(text, bytes) else text.encode())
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
