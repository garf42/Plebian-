#!/usr/bin/env python3
"""Validate a buildplan build directory.

Enforces the properties that must hold structurally rather than by discipline:
the constitution cap, non-vacuity on the intent predicate, force and origin
labels, oracle and risk assignment, edge closure, seam coverage, prefab probes,
a prefab row for every dependency in use at its version, gap expiry, demon
kill tests, and that every test and path a kill test names exists.

Usage:  python check.py build/ [--phase N]
Exit 0 = clean, exit 1 = violations found.
"""

import importlib.util
import json
import re
import sys
from pathlib import Path

FORCE = re.compile(r"\[(BINDING|ADVISORY)\]")
ORIGIN = re.compile(r"origin:\s*(specified|derived)")
CAP = re.compile(r"<!--\s*cap:\s*(\d+)\s*-->")
ORACLE = re.compile(r"^type:\s*(derivable|relational|differential|none)\s*$", re.M)
RISK = re.compile(r"^risk:\s*([\w,\s]+?)\s*$", re.M)
IN_EDGE = re.compile(r"^\s*-\s*in:\s*([\w.]+)", re.M)
KILL = re.compile(r"kill_test:\s*(\S+)")
GAP_ID = re.compile(r"^\s*-\s*(G\d+)\b")
VOLATILITY = re.compile(r"volatility:\s*(low|medium|high)")
LAST_REVIEWED = re.compile(r"last_reviewed:\s*(\S+)")

DEFAULT_CAP = 200
RISK_AXES = {"semantic", "reproducibility", "none"}
VOL_WINDOW = {"low": 99, "medium": 2, "high": 1}  # phases before a gap goes stale


def section(text, name):
    m = re.search(rf"^##\s+{re.escape(name)}\s*$(.*?)(?=^##\s|\Z)", text, re.M | re.S)
    return m.group(1) if m else ""


def clause_lines(body):
    out = []
    for line in body.splitlines():
        s = line.strip()
        if not s or s.startswith("<!--") or s.startswith("#"):
            continue
        if s.startswith("-") or s.startswith("["):
            out.append(s)
    return out


def load_jsonl(path, errors):
    rows = []
    if not path.exists():
        return rows
    for i, line in enumerate(path.read_text().splitlines(), 1):
        line = line.strip()
        if not line:
            continue
        try:
            rows.append(json.loads(line))
        except json.JSONDecodeError as e:
            errors.append(f"{path.name}:{i} is not valid JSON ({e.msg}) — "
                          "concurrent appends corrupt lines; use scripts/ledger.py")
    return rows


# --- constitution ------------------------------------------------------------

def check_constitution(path, errors, warnings):
    if not path.exists():
        errors.append("constitution.md missing")
        return set(), ""
    text = path.read_text()

    m = CAP.search(text)
    cap = int(m.group(1)) if m else DEFAULT_CAP
    if not m:
        warnings.append(f"constitution.md has no '<!-- cap: N -->' marker; assuming {DEFAULT_CAP}")
    n = len(text.splitlines())
    if n > cap:
        errors.append(
            f"constitution.md is {n} lines, cap is {cap}. Do not raise the cap — remove a "
            "line, or fix the tie-break order so the new rule is unnecessary."
        )

    for name in ("Intent predicate", "Source contracts", "Tie-break order", "Escalation rule"):
        if not section(text, name).strip():
            errors.append(f"constitution.md missing required section: {name}")

    intent = section(text, "Intent predicate")
    if intent.strip():
        if not FORCE.search(intent):
            errors.append("constitution.md intent predicate has no force label")
        if "non-vacuity" not in intent:
            errors.append(
                "intent predicate has no non-vacuity assertion. A predicate quantifying over "
                "rows is satisfied by an empty table, so the cheapest green build produces "
                "nothing. Write the assertion now, not eighteen nodes later."
            )

    order = [l for l in section(text, "Tie-break order").splitlines() if re.match(r"^\s*\d+\.", l)]
    if 0 < len(order) < 2:
        warnings.append("tie-break order has fewer than 2 rules; it will rarely discriminate")

    sources = set(re.findall(r"^###\s+(src\.[\w.]+)", text, re.M))
    return sources, text


# --- nodes -------------------------------------------------------------------

def check_node(path, errors, warnings):
    text = path.read_text()
    nid = path.stem

    for name in ("assume", "guarantee", "oracle"):
        if not section(text, name).strip():
            errors.append(f"{nid}: missing required section '{name}'")

    oracle = section(text, "oracle")
    if not ORACLE.search(oracle):
        errors.append(f"{nid}: oracle needs 'type: derivable|relational|differential|none'")
    elif "type: none" in oracle and "G" not in oracle and "gap" not in text.lower():
        warnings.append(f"{nid}: oracle type is 'none' but no gap is referenced")

    rm = RISK.search(oracle)
    if not rm:
        errors.append(f"{nid}: oracle section needs a 'risk:' axis line")
    else:
        axes = {a.strip() for a in rm.group(1).split(",") if a.strip()}
        bad = axes - RISK_AXES
        if bad:
            errors.append(
                f"{nid}: risk axis {sorted(bad)} not in the closed enum {sorted(RISK_AXES)}. "
                "A new axis is admitted only when a ledger entry proves one was missing."
            )

    for sec in ("assume", "guarantee", "clauses"):
        body = section(text, sec)
        inherited = any(FORCE.search(l) and not l.strip().startswith("-")
                        for l in body.splitlines())
        for line in clause_lines(body):
            if not inherited and not FORCE.search(line):
                errors.append(f"{nid}/{sec}: clause has no [BINDING]/[ADVISORY] label -> {line[:60]}")

    for line in clause_lines(section(text, "clauses")):
        if not ORIGIN.search(line):
            errors.append(f"{nid}/clauses: clause has no 'origin:' tag -> {line[:60]}")
        if "[BINDING]" in line and not KILL.search(line):
            errors.append(
                f"{nid}/clauses: BINDING clause names no kill_test -> {line[:60]} "
                "(a clause without a kill test is a comment)"
            )

    demons = section(text, "demons")
    for block in re.findall(r"-\s*(D\d+):(.*?)(?=\n\s*-\s*D\d+:|\Z)", demons, re.S):
        did, body = block
        if "kill_test:" not in body:
            errors.append(f"{nid}/{did}: demon has no kill_test")
        if "negative_check:" not in body:
            errors.append(f"{nid}/{did}: demon has no negative_check")
        elif re.search(r"negative_check:\s*pending", body) and "status: killed" in body:
            errors.append(
                f"{nid}/{did}: marked killed but negative_check is pending. "
                "A guard you have not seen fail is not known to work."
            )

    return nid, set(IN_EDGE.findall(section(text, "assume")))


# --- registers ---------------------------------------------------------------

def check_seams(rows, edges, errors, warnings):
    have = {r.get("seam") for r in rows}
    for nid, ins in edges.items():
        for up in ins:
            if up.startswith("src."):
                continue
            key = f"{up}->{nid}"
            if key not in have:
                errors.append(f"seam '{key}' is implied by {nid}'s assume but has no register entry")

    for r in rows:
        s = r.get("seam", "?")
        if r.get("tier") not in ("static", "replay"):
            errors.append(f"seam {s}: tier must be 'static' or 'replay'")
        if r.get("hazard") and r.get("tier") != "replay":
            errors.append(f"seam {s}: has a hazard but tier is not 'replay'")
        if r.get("status") not in ("pending", "driven", "regressed"):
            errors.append(f"seam {s}: status must be pending|driven|regressed")
        if r.get("status") == "driven" and not r.get("driver"):
            errors.append(f"seam {s}: marked driven with no driver test")
        if r.get("status") == "regressed":
            errors.append(f"seam {s}: REGRESSED — blocks can-i-build on {s.split('->')[-1]}")


def check_prefabs(rows, declared, errors, warnings):
    for r in rows:
        p = r.get("prefab", "?")
        pre = r.get("precondition")
        met = r.get("precondition_met", True)

        if pre and not r.get("precondition_check"):
            errors.append(
                f"prefab {p}: has a precondition but no precondition_check. Name the cheapest "
                "call that separates 'no access' from 'access, misbehaving'."
            )

        if pre and not met:
            if r.get("probed") or r.get("result"):
                errors.append(
                    f"prefab {p}: precondition unmet but a probe result is recorded. That result "
                    "answers 'do I have access', not 'does this misbehave at my dimensions' — "
                    "guarding a node on it builds a clause on a false observation."
                )
            else:
                warnings.append(f"prefab {p}: BLOCKED — {pre} (probe deferred, correctly)")
            continue

        if not r.get("probed"):
            errors.append(
                f"prefab {p}: probed is false. Libraries misbehave at your dimensions, "
                "not their tutorial's — probe at real sizes and run it twice."
            )
        if not r.get("probe_dims"):
            warnings.append(f"prefab {p}: no probe_dims recorded; a probe at default sizes proves little")
        for n in r.get("used_by", []):
            if n not in declared:
                errors.append(f"prefab {p}: used_by names '{n}', which has no node file")


def in_use(repo):
    """The dependencies Plebian uses, by manifest: (manifest, name, version). The server's
    and the fixtures' direct Go requirements, and the app's non-SDK dependencies."""
    out = []
    for mod in ("go.mod", "tests/fixtures/go.mod"):
        p = repo / mod
        if not p.exists():
            continue
        block = False
        for line in p.read_text().splitlines():
            s = line.strip()
            if s.startswith("require ("):
                block = True
                continue
            if block and s == ")":
                block = False
                continue
            if s.startswith("require ") and "(" not in s:
                s, block_line = s[len("require "):], True
            else:
                block_line = block
            if block_line and s and "// indirect" not in s and not s.startswith("//"):
                path, ver = s.split()[:2]
                if not path.startswith("plebian"):
                    out.append((mod, path, ver))
    pub = repo / "app" / "pubspec.yaml"
    if pub.exists():
        deps = re.search(r"^dependencies:\n((?:[ \t]+.*\n|\n)*)", pub.read_text(), re.M)
        for m in re.finditer(r"^  ([a-z0-9_]+):[ \t]*(\S+)[ \t]*$", deps.group(1) if deps else "", re.M):
            out.append(("app/pubspec.yaml", m.group(1), m.group(2)))
    return out


def check_prefab_coverage(rows, repo, errors):
    """Every dependency in use has a prefab row naming it at the version in use, so a
    probe of another version (or of nothing) cannot stand for it."""
    names = [r.get("prefab", "") for r in rows]
    for mod, path, ver in in_use(repo):
        if not any(path in n and ver in n for n in names):
            errors.append(f"prefab: {path} {ver} ({mod}) is in use but no prefabs.jsonl row names it at that version")


PROBE_TEST = re.compile(r"\bTest[A-Z0-9]\w*\*?")
PROBE_PATH = re.compile(r"(?<![\w./-])((?:tests|app|server|firmware|build|\.github)/[\w.*/-]*[\w*])")


def check_prefab_probes(rows, repo, errors):
    """Every Go test and every repository path a prefab row's probe names exists (a test
    ending in * names any test it begins), so no row stands on a probe nobody can run (row
    33 named TestPutGetWithKey, which no file defined; row 7 tests/probes/models/
    test_live_listing, which did not exist: n.proof D29)."""
    tests = set()
    for d in ("server", "tests", "firmware"):
        for p in (repo / d).rglob("*_test.go"):
            tests |= set(re.findall(r"^func (Test\w+)\(", p.read_text(errors="replace"), re.M))
    for r in rows:
        probe = r.get("probe") or ""
        for t in PROBE_TEST.findall(probe):
            if not (any(x.startswith(t[:-1]) for x in tests) if t.endswith("*") else t in tests):
                errors.append(f"prefab {r.get('prefab', '?')[:60]}: its probe names {t}, which no _test.go file defines")
        for path in PROBE_PATH.findall(probe):
            if not list(repo.glob(path)):
                errors.append(f"prefab {r.get('prefab', '?')[:60]}: its probe names {path}, which is not in the repository")


STEP_REF = re.compile(r"\bsteps\.([A-Za-z_][\w-]*)")
STEP_ID = re.compile(r"\s*(?:- )?id:\s*['\"]?([\w-]+)")


def check_workflows(repo, errors):
    """In each job of each workflow, no two steps share an id, and every steps.<id> the job
    reads (a step's run, if, with or env, or the job's outputs) is a step of that job, and,
    read from a step, one before it. GitHub refuses a workflow with a repeated id and reads a
    missing or later step's outcome as empty, so either one stopped probes.yml's in-use job
    or made its Results step read nothing (63fdb93: two steps with id models: n.proof D32).
    Read line by line, as every workflow here is written: jobs at two spaces, a job's steps
    as '- ' items under its steps: key."""
    for wf in sorted((repo / ".github" / "workflows").glob("*.y*ml")):
        jobs = {}  # job -> (ids: {id: (step, line)}, refs: [(id, step, line)])
        in_jobs, job, steps_ind, item_ind, step = False, None, None, None, -1
        for n, line in enumerate(wf.read_text().splitlines(), 1):
            body = line.lstrip()
            if not body or body.startswith("#"):
                continue
            ind = len(line) - len(body)
            if ind == 0:
                in_jobs, job = line.rstrip() == "jobs:", None
                continue
            if not in_jobs:
                continue
            if ind == 2:
                job, steps_ind, item_ind, step = line.strip().rstrip(":"), None, None, -1
                jobs[job] = ({}, [])
                continue
            if job is None:
                continue
            ids, refs = jobs[job]
            if body.rstrip() == "steps:":
                steps_ind = ind
                continue
            if steps_ind is not None:
                if item_ind is None and body.startswith("- "):
                    item_ind = ind
                if body.startswith("- ") and ind == item_ind:
                    step += 1
                elif ind <= steps_ind:
                    steps_ind, step = None, -1
            m = STEP_ID.fullmatch(line.rstrip()) if steps_ind is not None and item_ind is not None and ind in (item_ind, item_ind + 2) else None
            if m:
                sid = m.group(1)
                if sid in ids:
                    errors.append(f"workflow {wf.name} job {job}: step id {sid} at line {n} repeats line {ids[sid][1]}'s")
                else:
                    ids[sid] = (step, n)
            for sid in STEP_REF.findall(line):
                refs.append((sid, step if steps_ind is not None else -1, n))
        for job, (ids, refs) in jobs.items():
            for sid, step, n in refs:
                if sid not in ids:
                    errors.append(f"workflow {wf.name} job {job}: line {n} reads steps.{sid}, which no step of the job defines")
                elif step >= 0 and ids[sid][0] >= step:
                    errors.append(f"workflow {wf.name} job {job}: line {n} reads steps.{sid}, a step at or after its own")


def check_acceptance_runs(repo, errors):
    """Every func Test* in tests/acceptance/*_test.go but TestMain is run by server.yml: matched
    whole by one of the acceptance matrix's shards (run as -run '^(<shard>)$') or by a literal
    -run / -test.run pattern elsewhere in it (the pi job's). tests/acceptance is its own module,
    so a test no pattern reaches runs nowhere but demons.yml (TestSitesKeyedBySite: n.proof D51).
    The patterns and tests are read by compare_runs.acceptance, the gate's own reading (D52).
    shortcut: a pattern is read as Python re and a test name as one level (no '/'), which holds
    for every pattern server.yml has; read Go's -run splitting if a pattern names subtests."""
    spec = importlib.util.spec_from_file_location(
        "compare_runs", Path(__file__).resolve().parents[2] / "tests" / "acceptance" / "compare_runs.py")
    cr = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(cr)
    try:
        shards, runs, tests = cr.acceptance(repo)
    except OSError as e:
        errors.append(f"server.yml or tests/acceptance cannot be read: {e} (n.proof D51)")
        return
    for f, name in tests:
        if not any(re.search(p, name) for p in shards + runs):
            errors.append(f"tests/acceptance/{f} {name}: no shard or -run pattern of server.yml runs it (n.proof D51)")


RELEASE_CHECK = re.compile(r'^\s*python3 -I tests/acceptance/status\.py check README\.md .*--sha "\$SHA"\s*$', re.M)


def check_release_sha(repo, errors):
    """release.yml runs status.py check README.md with --sha "$SHA", without which the
    cited run's event, head commit and gate jobs' conclusions are never read (n.proof D53)."""
    try:
        text = (Path(repo) / ".github" / "workflows" / "release.yml").read_text()
    except OSError as e:
        errors.append(f"release.yml cannot be read: {e} (n.proof D53)")
        return
    if not RELEASE_CHECK.search(text):
        errors.append('release.yml runs no `python3 -I tests/acceptance/status.py check README.md … --sha "$SHA"` (n.proof D53)')


GATE_RUN = "python3 -I tests/acceptance/compare_runs.py gate results.txt"


# The keys server.yml's workflow, server job and its steps hold, none of which lets a failing step
# leave the job green (continue-on-error, shell, defaults, env, working-directory and
# timeout-minutes can, so none of them is here) (n.proof D54).
GATE_KEYS = {0: {"name", "on", "permissions", "concurrency", "jobs"},
             4: {"needs", "if", "strategy", "runs-on", "steps"},
             8: {"name", "uses", "with", "if", "run"}}


def yaml_keys(lines, indent):
    """(key, value) of each line at this indent that is no comment; a line that is no plain
    `key: value` (a flow mapping, a quoted key) is (the line, None), so no allowed key matches.
    Lines are split on "\n" alone (read_text has made CR and CRLF "\n", YAML's line breaks), so
    a U+2028 or form feed never ends a line here that the workflow's reader reads on."""
    out = []
    for ln in lines:
        if ln.strip(" \t") and not ln.lstrip().startswith("#") and len(ln) - len(ln.lstrip(" ")) == indent:
            m = re.fullmatch(r" *([\w-]+):(?:[ \t]+(.*?))?[ \t]*", ln)
            out.append((m.group(1), m.group(2) or "") if m else (ln.strip(), None))
    return out


def check_release_gate(repo, errors):
    """server.yml's server job runs the Release gate so that its red fails the job: the job
    runs under `if: always()`, a step of it is exactly `if: always()` and `run: GATE_RUN` (each
    alone on its line at the step's indent, nothing continued below), and the workflow, the job
    and its steps hold no key outside GATE_KEYS; '|| true', continue-on-error, a shell or
    defaults that exit 0, `if: false`, or no gate step left the job green on a red gate, and
    status.py --sha reads the job's success (n.proof D54). Read line by line, as
    check_workflows reads: jobs at two spaces, their keys at four, steps as '- ' at six, a
    step's keys at eight; only the lines after `steps:` up to the job's next key are steps."""
    try:
        text = (Path(repo) / ".github" / "workflows" / "server.yml").read_text()
    except OSError as e:
        errors.append(f"server.yml cannot be read: {e} (n.proof D54)")
        return
    job = re.search(r"^  server:\n((?:(?: {4}.*|[ \t]*)\n)*)", text, re.M)
    body = job.group(1) if job else ""
    m = re.search(r"^    steps:[ \t]*\n", body, re.M)
    head, steps = (body[:m.start()], body[m.end():]) if m else (body, "")
    rest = re.search(r"^ {0,4}[^ #\n]", steps, re.M)
    if rest:
        head, steps = head + steps[rest.start():], steps[:rest.start()]
    job_keys = yaml_keys(head.split("\n"), 4)
    found = [("the workflow", yaml_keys(text.split("\n"), 0), GATE_KEYS[0]), ("the server job", job_keys, GATE_KEYS[4])]
    gate = False
    for step in re.split(r"^      - ", steps, flags=re.M)[1:]:
        lines = ("        " + step).split("\n")
        keys = yaml_keys(lines, 8)
        found.append((f"the server job's step `{lines[0].strip()}`", keys, GATE_KEYS[8]))
        gate |= sorted(kv for kv in keys if kv[0] in ("if", "run")) == [("if", "always()"), ("run", GATE_RUN)] and all(
            not ln.strip(" \t") or len(ln) - len(ln.lstrip(" ")) == 8 for ln in lines)
    for where, keys, allowed in found:
        for k, v in keys:
            if k not in allowed:
                errors.append(f"server.yml: {where} has `{k}`, which can leave a failing step's job green (n.proof D54)")
    if [v for k, v in job_keys if k == "if"] != ["always()"]:
        errors.append("server.yml's server job does not run under `if: always()` alone (n.proof D54)")
    if not gate:
        errors.append(f"server.yml's server job has no step whose run is `{GATE_RUN}` alone, under `if: always()` alone (n.proof D54)")


KILL_PASS, KILL_FAIL = "tests/demons/kill.sh pass", "tests/demons/kill.sh fail"
# The keys demons.yml's workflow, its demon job, that job's env and its steps hold, none of which
# lets a red control or a red kill test leave the job green or run with the demon installed
# early: continue-on-error, a job `if:`, defaults or shell (`true {0}` runs nothing), env
# beyond the matrix's three (BASH_ENV runs a file before every step) and working-directory are
# not here (n.proof D62, D66, D67).
DEMON_KEYS = {0: GATE_KEYS[0], 4: {"strategy", "runs-on", "timeout-minutes", "env", "steps"},
              6: {"DEMON", "KILL_TEST", "KILL_DIR"}, 8: {"name", "uses", "with", "id", "if", "run"}}


def check_demons_control(repo, errors):
    """demons.yml's demon job runs its kill test green without the demon before the demon is
    installed, so a red with it is the demon's (n.proof D62): a step whose run is KILL_PASS
    alone comes before every step that installs a demon (holds `git apply` or names a patch),
    a step whose run is KILL_FAIL alone comes after one, those two steps hold only a name and
    their run, and the workflow, the job, its env and its steps hold no key outside DEMON_KEYS
    (D66, D67). Read as check_release_gate reads server.yml: the job at two spaces, its keys at
    four, its env's at six, steps as '- ' at six up to the job's next key, a step's keys at eight."""
    try:
        text = (Path(repo) / ".github" / "workflows" / "demons.yml").read_text()
    except OSError as e:
        errors.append(f"demons.yml cannot be read: {e} (n.proof D62)")
        return
    job = re.search(r"^  demon:\n((?:(?: {4}.*|[ \t]*)\n)*)", text, re.M)
    body = job.group(1) if job else ""
    m = re.search(r"^    steps:[ \t]*\n", body, re.M)
    head, steps = (body[:m.start()], body[m.end():]) if m else (body, "")
    rest = re.search(r"^ {0,4}[^ #\n]", steps, re.M)
    if rest:
        head, steps = head + steps[rest.start():], steps[:rest.start()]
    env = re.search(r"^    env:[ \t]*\n((?:(?: {6}.*|[ \t]*)\n)*)", head, re.M)
    found = [("the workflow", yaml_keys(text.split("\n"), 0), DEMON_KEYS[0]), ("the demon job", yaml_keys(head.split("\n"), 4), DEMON_KEYS[4]),
             ("the demon job's env", yaml_keys(env.group(1).split("\n"), 6) if env else [], DEMON_KEYS[6])]
    kinds = []
    for step in re.split(r"^      - ", steps, flags=re.M)[1:]:
        lines = ("        " + step).split("\n")
        keys = yaml_keys(lines, 8)
        found.append((f"the demon job's step `{lines[0].strip()}`", keys, DEMON_KEYS[8]))
        runs = [v for k, v in keys if k == "run"]
        alone = sorted(k for k, _ in keys) == ["name", "run"] and all(
            not ln.strip(" \t") or len(ln) - len(ln.lstrip(" ")) == 8 for ln in lines)
        kinds.append("pass" if alone and runs == [KILL_PASS] else "fail" if alone and runs == [KILL_FAIL]
                     else "apply" if re.search(r"git apply|\bpatch\b", step) else "")
    first_apply = kinds.index("apply") if "apply" in kinds else len(kinds)
    if "pass" not in kinds[:first_apply]:
        errors.append(f"demons.yml's demon job has no step `run: {KILL_PASS}` alone before the demon's install: "
                      "a red with the demon would prove nothing (n.proof D62)")
    if "fail" not in kinds[first_apply:]:
        errors.append(f"demons.yml's demon job has no step `run: {KILL_FAIL}` alone after the demon's install (n.proof D62)")
    for where, keys, allowed in found:
        for k, _ in keys:
            if k not in allowed:
                errors.append(f"demons.yml: {where} has `{k}`, which can let a red control or kill test by (n.proof D62, D67)")


def check_gaps(path, phase, declared, errors, warnings):
    if not path.exists():
        warnings.append("gaps.md missing — agents have nowhere to escalate")
        return set()
    ids = set()
    for block in re.split(r"\n(?=\s*-\s*G\d+)", path.read_text()):
        m = GAP_ID.search(block)
        if not m:
            continue
        gid = m.group(1)
        ids.add(gid)
        vm = VOLATILITY.search(block)
        if not vm:
            errors.append(f"{gid}: no volatility (low|medium|high). Without expiry a gap register "
                          "only grows — the amendment problem in a new file.")
            continue
        lm = LAST_REVIEWED.search(block)
        if not lm:
            errors.append(f"{gid}: no last_reviewed")
        elif phase is not None:
            last = re.sub(r"\D", "", lm.group(1))
            if last.isdigit() and phase - int(last) > VOL_WINDOW[vm.group(1)]:
                errors.append(
                    f"{gid}: volatility {vm.group(1)}, last reviewed phase {last}, now phase "
                    f"{phase} — stale. Every gap is a decision taken by default."
                )
        if "Blocks:" not in block:
            warnings.append(f"{gid}: names no blocking node; it will never surface for review")
    return ids


def check_ledger(rows, clause_ids, errors, warnings):
    seen = set()
    for r in rows:
        lid = r.get("id", "?")
        if lid in seen:
            errors.append(f"ledger {lid}: duplicate id — interleaved append; use scripts/ledger.py")
        seen.add(lid)
        if not r.get("clause"):
            errors.append(f"ledger {lid}: no clause. An entry with no clause is a fix that recurs.")
        red = r.get("rediscovered")
        if red and red not in clause_ids:
            errors.append(f"ledger {lid}: rediscovered names '{red}', which is not a known clause id")
    redis = sum(1 for r in rows if r.get("rediscovered"))
    if rows and redis:
        warnings.append(
            f"rediscovery rate {redis}/{len(rows)} — each is a packet-assembly failure "
            "(clause absent from the packet, or present and unattended)"
        )


def first_red_module(root):
    p = root.resolve().parent / "tests" / "acceptance" / "first_red.py"
    if not p.exists():
        return None
    spec = importlib.util.spec_from_file_location("first_red", p)
    m = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(m)
    return m


def check_first_red(root, errors):
    """Every acceptance assertion has a first_red for its predicate as written: the
    repository's results record (tests/acceptance/first_red.py), seeded from CI's RESULT
    lines and local demon runs, each red stamped with the predicate it was seen with."""
    m = first_red_module(root)
    for k in m.missing() if m else []:
        errors.append(f"assertion {k} has no first_red for its predicate (@stamp). A test never "
                      "seen red is not known to be a test: see it red (a demon, the undriven run, "
                      "or the run that broke it) and record that run with tests/acceptance/first_red.py")
    for r in m.foreign() if m else []:
        errors.append(f"first_red.jsonl holds a record first_red.py did not write: {r.get('assertion')}@"
                      f"{r.get('stamp')} with fields {sorted(r)}. It counts for nothing: record the red "
                      "from its run's log (first_red.py fetch RUN or add LOG --where TEXT)")
    if m and m.dart_stamps() != (m.SEAM_STAMPS.read_text() if m.SEAM_STAMPS.exists() else ""):
        errors.append(f"{m.SEAM_STAMPS.name} is not what first_red.py dart writes from {m.SEAM.name}: the app "
                      "halves' RESULT lines would carry stamps of other predicates. Run tests/acceptance/first_red.py dart")


# A test a kill_test names: a Go test, a quoted test name, an acceptance assertion
# ("A14 drafted_with_outside_words, ..." read against the assertion ids in tests/acceptance),
# else the file. A demon names every one of these its kill_test line holds, files included.
GO_TEST = re.compile(r"\bTest[A-Z0-9]\w*")
QUOTED = re.compile(r'"([^"]+)"')
SCENARIO_IDS = re.compile(r"\b(A\d\d)\s+((?:[a-z][a-z0-9_]*)(?:,\s*[a-z][a-z0-9_]*)*)")
PATH = re.compile(r"[\w.-]+(?:/[\w.-]+)+")


def named_tests(text, assertion_ids, files):
    out = set()
    for item in text.split(";"):
        found = set(GO_TEST.findall(item)) | set(QUOTED.findall(item))
        for sc, ids in SCENARIO_IDS.findall(item):
            found |= {f"{sc} {a}" for a in re.split(r",\s*", ids) if a in assertion_ids}
        out |= found | set(PATH.findall(item)) if files or not found else found
    return out


def clause_kill_text(line):
    """What a clause names as its kill test: '(kill_test: …)' to its closing parenthesis,
    else 'kill_test: …' to the end of the line."""
    i = line.find("kill_test:")
    if i < 0:
        return ""
    if line[:i].rstrip().endswith("("):
        depth, j = 1, i
        while j < len(line) and depth:
            depth += {"(": 1, ")": -1}.get(line[j], 0)
            j += 1
        return line[i + len("kill_test:"):j - 1 if depth == 0 else j]
    return line[i + len("kill_test:"):]


# Clause kill tests named by no demon of their node: each a demon owed, to install and see
# red. A listed one no longer missing is a warning to drop it from the list; an unlisted one
# is a failure. The seven on record when the rule came in (round 4) have their demons or
# name the test that has (round 5).
NO_DEMON_YET = set()


def check_clause_kill_tests(nodes_dir, assertion_ids, errors, warnings):
    """Every test a node's clauses name as a kill test is named by one of that node's demons
    seen red: a clause whose kill test no demon ever turned red is guarded by a test not
    known to work (L0146, L0155)."""
    missing = set()
    for f in sorted(nodes_dir.glob("*.md")):
        text, nid = f.read_text(), f.stem
        demoned = set()
        for _, body in re.findall(r"-\s*(D\d+):(.*?)(?=\n\s*-\s*D\d+:|\Z)", section(text, "demons"), re.S):
            km = re.search(r"kill_test:(.*)", body)
            if km and re.search(r"negative_check:\s*seen red", body):
                demoned |= named_tests(km.group(1), assertion_ids, True)
        for line in clause_lines(section(text, "clauses")):
            for t in sorted(named_tests(clause_kill_text(line), assertion_ids, False) - demoned):
                missing.add((nid, t))
    for nid, t in sorted(missing - NO_DEMON_YET):
        errors.append(f"{nid}/clauses: kill test {t} is named by no demon of {nid} seen red. "
                      "Install the demon it kills, see it red, and record it under ## demons")
    for nid, t in sorted(NO_DEMON_YET - missing):
        warnings.append(f"{nid}: kill test {t} now has its demon; drop it from check.py's NO_DEMON_YET")


def kill_texts(nodes_dir):
    """(node, where, text) for every kill test a node names: each demon's kill_test line
    and each clause's."""
    out = []
    for f in sorted(nodes_dir.glob("*.md")):
        text, nid = f.read_text(), f.stem
        for did, body in re.findall(r"-\s*(D\d+):(.*?)(?=\n\s*-\s*D\d+:|\Z)", section(text, "demons"), re.S):
            km = re.search(r"kill_test:(.*)", body)
            if km:
                out.append((nid, did, km.group(1)))
        for i, line in enumerate(clause_lines(section(text, "clauses")), 1):
            k = clause_kill_text(line)
            if k:
                out.append((nid, f"clause {i}", k))
    return out


def check_kill_test_names(nodes_dir, repo, assertions, errors):
    """Every test and path a kill_test names exists: a Go Test* func in the _test.go file or
    package directory named before it (else in any _test.go), a quoted test name in a file
    under app/, an assertion id of the scenario it follows (every word after an A## is one:
    assertions holds (scenario, id) pairs, '*' for a helper's site any scenario reaches), a
    repository path (a demon's patch under tests/demons among them). A kill test that names
    nothing kills nothing: the TP nodes named pseudo-paths such as tests/store/test_rebuild_hash
    that only mapped by convention to a Go func (n.proof D38); an id checked only when it held
    an underscore, against every scenario's, let "A20 deploye" and "A17
    uninstall_ends_every_process" through (n.proof D43)."""
    go = {}
    for d in ("server", "tests", "firmware"):
        for p in (repo / d).rglob("*_test.go"):
            go[p] = set(re.findall(r"^func (Test\w+)\(", p.read_text(errors="replace"), re.M))
    every = set().union(*go.values()) if go else set()
    dart = "\n".join(p.read_text(errors="replace").replace("\\", "")
                     for p in (repo / "app").rglob("*.dart")) if (repo / "app").is_dir() else ""
    token = re.compile(PROBE_PATH.pattern + r"|(\bTest[A-Z0-9]\w*)")
    for nid, where, text in kill_texts(nodes_dir):
        ctx = None
        for m in token.finditer(text):
            path, t = m.group(1), m.group(2)
            if path:
                if not list(repo.glob(path)):
                    errors.append(f"{nid}/{where}: its kill_test names {path}, which is not in the repository")
                ctx = repo / path
                continue
            if ctx is not None and ctx.name.endswith("_test.go"):
                have, place = go.get(ctx, set()), f"{ctx.relative_to(repo).as_posix()} does not define"
            elif ctx is not None and ctx.is_dir():
                have = set().union(*(v for p, v in go.items() if p.parent == ctx))
                place = f"no _test.go in {ctx.relative_to(repo).as_posix()} defines"
            else:
                have, place = every, "no _test.go file defines"
            if t not in have:
                errors.append(f"{nid}/{where}: its kill_test names {t}, which {place}")
        for q in QUOTED.findall(text):
            if q not in dart:
                errors.append(f'{nid}/{where}: its kill_test names "{q[:60]}", which no file under app/ holds')
        for sc, ids in SCENARIO_IDS.findall(text):
            for a in re.split(r",\s*", ids):
                if (sc, a) not in assertions and ("*", a) not in assertions:
                    errors.append(f"{nid}/{where}: its kill_test names {sc} {a}, which no assertion of {sc} in tests/acceptance or the app halves is")


def check_seam_drivers(rows, repo, errors):
    """Every Go test a seam's driver names exists (a trailing * names a family of them): a
    seam driven by a test no file defines is driven by nothing, and its row still read
    'driven' (n.store->n.grammar named TestSealVerify, a test no commit held; n.proof D46)."""
    every = set()
    for d in ("server", "tests", "firmware"):
        for p in (repo / d).rglob("*_test.go"):
            every |= set(re.findall(r"^func (Test\w+)\(", p.read_text(errors="replace"), re.M))
    for r in rows:
        for t in sorted(set(PROBE_TEST.findall(r.get("driver") or ""))):
            if not (any(e.startswith(t[:-1]) for e in every) if t.endswith("*") else t in every):
                errors.append(f"seam {r.get('seam', '?')}: its driver names {t}, which no _test.go file defines")


# --- driver ------------------------------------------------------------------

def blocked_manifest(root):
    """Everything the human owes the build, derived — never maintained by hand."""
    items = []
    const = root / "constitution.md"
    if const.exists():
        text = const.read_text()
        for m in re.finditer(r"^###\s+(src\.[\w.]+)(.*?)(?=^###\s|^##\s|\Z)", text, re.M | re.S):
            am = re.search(r"^\s*-\s*access:\s*(.+)$", m.group(2), re.M)
            if am and am.group(1).strip().lower().startswith(("blocked", "**blocked")):
                need = re.sub(r"^\**blocked\**:?\s*", "", am.group(1).strip(), flags=re.I)
                items.append((m.group(1), need or "unspecified"))

    for r in load_jsonl(root / "prefabs.jsonl", []):
        if r.get("precondition") and not r.get("precondition_met", True):
            items.append((r.get("prefab", "?"), r["precondition"]))

    if not items:
        print("nothing blocked — no provisioning owed")
        return 0

    print("Provisioning manifest — supply these before phase 0:\n")
    for what, need in items:
        print(f"  {what}\n      needs: {need}")
    print(f"\n{len(items)} blocked. Probes on these are deferred, not failed.")
    return 0


def main(argv):
    root = Path(argv[1] if len(argv) > 1 else "build")
    if "--blocked" in argv:
        return blocked_manifest(root)
    phase = None
    if "--phase" in argv:
        try:
            phase = int(argv[argv.index("--phase") + 1])
        except (IndexError, ValueError):
            pass

    errors, warnings = [], []
    sources, _ = check_constitution(root / "constitution.md", errors, warnings)

    nodes_dir = root / "nodes"
    if not nodes_dir.is_dir():
        errors.append("nodes/ directory missing")
        return report(errors, warnings)

    declared, edges, clause_ids = set(), {}, set()
    for f in sorted(nodes_dir.glob("*.md")):
        nid, ins = check_node(f, errors, warnings)
        declared.add(nid)
        edges[nid] = ins
        clause_ids |= set(re.findall(r"\(clause:\s*(\S+?)\)", f.read_text()))

    for nid, ins in edges.items():
        for up in ins:
            if up.startswith("src."):
                if up not in sources:
                    errors.append(f"{nid}: assumes {up}, which has no source contract")
            elif up not in declared:
                errors.append(f"{nid}: assumes upstream '{up}', which has no node file")

    check_seams(load_jsonl(root / "seams.jsonl", errors), edges, errors, warnings)
    check_seam_drivers(load_jsonl(root / "seams.jsonl", errors), root.resolve().parent, errors)
    check_prefabs(load_jsonl(root / "prefabs.jsonl", errors), declared, errors, warnings)
    check_prefab_coverage(load_jsonl(root / "prefabs.jsonl", errors), root.resolve().parent, errors)
    check_prefab_probes(load_jsonl(root / "prefabs.jsonl", errors), root.resolve().parent, errors)
    check_workflows(root.resolve().parent, errors)
    check_acceptance_runs(root.resolve().parent, errors)
    check_release_sha(root.resolve().parent, errors)
    check_release_gate(root.resolve().parent, errors)
    check_demons_control(root.resolve().parent, errors)
    check_gaps(root / "gaps.md", phase, declared, errors, warnings)
    check_ledger(load_jsonl(root / "ledger.jsonl", errors), clause_ids, errors, warnings)
    check_first_red(root, errors)
    fr = first_red_module(root)
    check_clause_kill_tests(nodes_dir, {a for _, a, _ in fr.sites()} if fr else set(), errors, warnings)
    check_kill_test_names(nodes_dir, root.resolve().parent,
                          {(sc, a) for sc, a, _ in fr.sites() | fr.dart_sites()} if fr else set(), errors)

    if not (root / "seams.jsonl").exists():
        errors.append("seams.jsonl missing — every integration defect lives on an edge")
    if not (root / "ledger.jsonl").exists():
        warnings.append("ledger.jsonl missing — resolved surprises have nowhere to land")

    return report(errors, warnings)


def report(errors, warnings):
    for w in warnings:
        print(f"warn  {w}")
    for e in errors:
        print(f"FAIL  {e}")
    if errors:
        print(f"\n{len(errors)} violation(s).")
        return 1
    print(f"\nclean ({len(warnings)} warning(s))")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
