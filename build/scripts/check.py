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
import os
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


PROBE_TEST = re.compile(r"\bTest[A-Z0-9_]\w*\*?")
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

# What the narrow reader refuses anywhere in a file: a tab, CR (CRLF line ends), a BOM, NEL,
# U+2028/U+2029 (line breaks to one YAML reader and not to another) and every other control.
NARROW_BAD = re.compile("[\x00-\x09\x0b-\x1f\x7f-\x9f\ufeff\u2028\u2029]")
NARROW_KEY = re.compile(r"([A-Za-z_][A-Za-z0-9_-]*):(?: +(.*))?")
NARROW_QUOTED = re.compile(r"'(?:[^']|'')*'|\"(?:[^\"\\]|\\.)*\"")
_ITEMS = rf"(?:[^\]\['\"{{}}]|{NARROW_QUOTED.pattern})*"
# a quoted scalar or a flow collection of one level, closed on its line, and the comment after it
NARROW_CLOSED = re.compile(rf"({NARROW_QUOTED.pattern}|\[{_ITEMS}\]|\{{{_ITEMS}\}})(?: +#.*)?")


class Narrow(dict):
    """A mapping read by narrow_yaml; at[key] is the line its key is on."""
    at = None


def narrow_yaml(text):
    """The workflow as nested Narrow mappings, lists and strings, read from the narrow form the
    workflows here are written in, and ValueError naming the line of anything else, so a form
    this reader did not foresee is refused, never read past (n.proof D74). Read: block mappings
    of unquoted `key: value` lines (a comment after `key:` is no value) and block sequences of
    `- ` items, every line of a block at one indent; a value is a `|` or `>` block scalar, a
    plain scalar (a ` #` ends it), or a quoted scalar or a flow collection closed on its own
    line (kept as written). Refused: a key repeated in one mapping (YAML readers keep the
    last), a quoted or merge key, a second document's or a directive's line, an anchor, alias
    or tag, a value continued on a deeper line, a line deeper than its block's with no key to
    hold it, and the characters of NARROW_BAD. shortcut: the runner's python3 -I has no YAML
    parser; read through one if the plan job installs one."""
    bad = NARROW_BAD.search(text)
    if bad:
        raise ValueError(f"line {text.count(chr(10), 0, bad.start()) + 1} holds {bad.group()!r}")
    lines = list(enumerate(text.split("\n"), 1))
    pos = 0

    def indent(ln):
        return len(ln) - len(ln.lstrip(" "))

    def skip():  # past blank lines and comments
        nonlocal pos
        while pos < len(lines) and (not lines[pos][1].strip(" ") or lines[pos][1].lstrip(" ").startswith("#")):
            pos += 1

    def deeper(i):  # the indent of the next line that holds anything, when it is deeper than i
        skip()
        return indent(lines[pos][1]) if pos < len(lines) and indent(lines[pos][1]) > i else None

    def block(i):  # the block deeper than i, or None
        j = deeper(i)
        if j is None:
            return None
        return seq(j) if re.match(r"-(?: |$)", lines[pos][1][j:]) else mapping(j, None)

    def value(n, i, v):
        nonlocal pos
        if not v or v.startswith("#"):
            return block(i)
        if re.fullmatch(r"[|>][-+]?", v):
            start = pos
            while pos < len(lines) and (not lines[pos][1].strip(" ") or indent(lines[pos][1]) > i):
                pos += 1
            body = [ln for _, ln in lines[start:pos]]
            cut = min((indent(ln) for ln in body if ln.strip(" ")), default=0)
            return "\n".join(ln[cut:] for ln in body).rstrip("\n") + "\n"
        if v[0] in "&*!%@`|>?" or re.match(r"-(?: |$)", v):
            raise ValueError(f"line {n}: `{v}` begins with a YAML indicator this check does not read")
        if v[0] in "'\"[{":
            m = NARROW_CLOSED.fullmatch(v)
            if not m or re.search(r"[\[{,:] *[&*!]", NARROW_QUOTED.sub("", m.group(1))):
                raise ValueError(f"line {n}: `{v}` is no quoted scalar or flow collection closed on its line")
            v = m.group(1)
        else:
            v = v.split(" #")[0].rstrip(" ")
        if deeper(i) is not None:
            raise ValueError(f"line {lines[pos][0]} continues the value of line {n}")
        return v

    def mapping(i, first):
        nonlocal pos
        out = Narrow()
        out.at = {}
        while True:
            if first:
                n, body = first
                first = None
            else:
                skip()
                if pos == len(lines) or indent(lines[pos][1]) < i:
                    return out
                n, ln = lines[pos]
                if indent(ln) > i:
                    raise ValueError(f"line {n} is deeper than its block, under no key")
                pos += 1
                body = ln[i:]
            m = NARROW_KEY.fullmatch(body)
            if not m:
                raise ValueError(f"line {n}: `{body.strip()}` is no unquoted `key: value` line")
            if m.group(1) in out:
                raise ValueError(f"line {n} repeats the key `{m.group(1)}` of line {out.at[m.group(1)]}")
            out.at[m.group(1)] = n
            out[m.group(1)] = value(n, i, (m.group(2) or "").rstrip(" "))

    def seq(i):
        nonlocal pos
        out = []
        while True:
            skip()
            if pos == len(lines) or indent(lines[pos][1]) < i:
                return out
            n, ln = lines[pos]
            if indent(ln) > i or not re.match(r"-(?: |$)", ln[i:]):
                raise ValueError(f"line {n}: `{ln.strip()}` is no `- ` item of the list above it")
            pos += 1
            rest = ln[i + 1:].lstrip(" ")
            j = len(ln) - len(rest)
            out.append(mapping(j, (n, rest)) if NARROW_KEY.fullmatch(rest) else value(n, i, rest.rstrip(" ")))

    return mapping(0, None)  # reads to the end: every line is at an indent of 0 or more


def read_workflow(repo, name, errors, why):
    """narrow_yaml of .github/workflows/<name>, or None with the reason in errors."""
    try:
        return narrow_yaml((Path(repo) / ".github" / "workflows" / name).read_bytes().decode("utf-8"))
    except OSError as e:
        errors.append(f"{name} cannot be read: {e} (n.proof {why})")
    except (UnicodeDecodeError, ValueError) as e:
        errors.append(f"{name}: {e}: a form check.py does not read, so its keys are unread (n.proof {why}, D74)")
    return None


def refuse_keys(name, where, node, allowed, errors, why):
    """Every key of node outside allowed is an error naming its line; a node that is no block of
    `key: value` lines is one too."""
    if not isinstance(node, Narrow):
        errors.append(f"{name}: {where} is no block of `key: value` lines, {why}")
        return Narrow()
    for k in node:
        if k not in allowed:
            errors.append(f"{name}: {where} has `{k}` (line {node.at[k]}), {why}")
    return node


def check_release_gate(repo, errors):
    """server.yml's server job runs the Release gate so that its red fails the job: the job
    runs under `if: always()`, a step of it is exactly `if: always()` and `run: GATE_RUN`, and
    the workflow, the job and its steps hold no key outside GATE_KEYS; '|| true',
    continue-on-error, a shell or defaults that exit 0, `if: false`, or no gate step left the
    job green on a red gate, and status.py --sha reads the job's success (n.proof D54). Read
    by narrow_yaml, which refuses any form it does not read (D74)."""
    why = "which can leave a failing step's job green (n.proof D54)"
    wf = read_workflow(repo, "server.yml", errors, "D54")
    if wf is None:
        return
    refuse_keys("server.yml", "the workflow", wf, GATE_KEYS[0], errors, why)
    jobs = wf.get("jobs")
    job = refuse_keys("server.yml", "the server job", jobs.get("server") if isinstance(jobs, Narrow) else None, GATE_KEYS[4], errors, why)
    steps = job.get("steps") if isinstance(job.get("steps"), list) else []
    gate = False
    for n, step in enumerate(steps, 1):
        step = refuse_keys("server.yml", f"the server job's step {n}", step, GATE_KEYS[8], errors, why)
        gate |= step.get("if") == "always()" and step.get("run") == GATE_RUN
    if job.get("if") != "always()":
        errors.append("server.yml's server job does not run under `if: always()` alone (n.proof D54)")
    if not gate:
        errors.append(f"server.yml's server job has no step whose run is `{GATE_RUN}` alone, under `if: always()` alone (n.proof D54)")


KILL_PASS, KILL_FAIL = "tests/demons/kill.sh pass", "tests/demons/kill.sh fail"
KILL_INSTALL = 'git apply "tests/demons/${{ matrix.demon }}.patch" && git diff --stat'
# The keys demons.yml's workflow, its demon job, its strategy and matrix and its steps hold, none
# of which lets a red control or a red kill test leave the job green or run with the demon
# installed early: continue-on-error, a job `if:`, defaults or shell (`true {0}` runs nothing),
# container, services and working-directory are not here (n.proof D62, D66, D67); the job's env
# is DEMON_ENV exactly (BASH_ENV runs a file before every step, a KILL_TEST that is a pattern
# reads another test's red as the kill: D67, D75).
DEMON_KEYS = {0: GATE_KEYS[0], 4: {"strategy", "runs-on", "timeout-minutes", "env", "steps"},
              8: {"name", "uses", "with", "id", "if", "run"}, "strategy": {"fail-fast", "matrix"}, "matrix": {"include"}}
DEMON_ENV = {"DEMON": "${{ matrix.demon }}", "KILL_TEST": "${{ matrix.scenario }}",
             "KILL_DIR": "${{ matrix.dir || 'tests/acceptance' }}"}
# A matrix row: a demon (its patch under tests/demons), a Go test name with an optional subtest
# and no pattern character (kill.sh runs it as -run "^$KILL_TEST$"), and a directory of the
# repository, every segment a name (D75).
DEMON_ROW = re.compile(r"\{demon: ([a-z_]+\.[a-z_]+-D[0-9]+), scenario: (Test[A-Za-z0-9_]*(?:/[A-Za-z0-9_]+)?)"
                       r"(?:, dir: ([A-Za-z0-9_-]+(?:/[A-Za-z0-9_-]+)*))?\}")

# The demon job's steps before its control, as demons.yml writes them: the checkout, Go, the host
# packages, the speech models and restic. Held whole, so no step before the control installs a
# demon or edits kill.sh, a test, GITHUB_ENV or GITHUB_PATH, and none runs a local or docker
# action that could (n.proof D62, D80).
DEMON_PREFIX = narrow_yaml(r"""steps:
  - uses: actions/checkout@v7
  - uses: actions/setup-go@v7
    with:
      go-version-file: go.mod
      cache-dependency-path: |
        go.sum
        tests/fixtures/go.sum
        tests/acceptance/go.sum
  - name: Host packages
    run: sudo apt-get update -qq && sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -qq libopus-dev espeak-ng bubblewrap pkg-config poppler-utils
  - name: Speech models (pinned in server/ops/speech.go)
    id: speech
    uses: actions/cache@v6
    with:
      path: ${{ runner.temp }}/speech
      key: speech-${{ hashFiles('server/ops/speech.go') }}
  - name: Fetch speech models
    if: steps.speech.outputs.cache-hit != 'true'
    run: |
      mkdir -p "$RUNNER_TEMP/speech" && cd "$RUNNER_TEMP/speech"
      grep -o 'sherpaReleases + "[^"]*"' "$GITHUB_WORKSPACE/server/ops/speech.go" | sed 's/sherpaReleases + "//; s/"$//' | while read -r p; do
        curl -sSfL --retry 5 --retry-all-errors -o "$(basename "$p")" "https://github.com/k2-fsa/sherpa-onnx/releases/download/$p"
      done
      for f in *.tar.bz2; do tar -xjf "$f"; done
  - name: restic (pinned, checked against its release's SHA256SUMS)
    run: |
      cd "$RUNNER_TEMP" && rv=0.20.0 && ra=$(dpkg --print-architecture)
      curl -sSfL --retry 5 --retry-all-errors -o "restic_${rv}_linux_${ra}.bz2" "https://github.com/restic/restic/releases/download/v${rv}/restic_${rv}_linux_${ra}.bz2"
      curl -sSfL --retry 5 --retry-all-errors -o restic.SHA256SUMS "https://github.com/restic/restic/releases/download/v${rv}/SHA256SUMS"
      grep " restic_${rv}_linux_${ra}.bz2\$" restic.SHA256SUMS | sha256sum -c -
      bunzip2 -c "restic_${rv}_linux_${ra}.bz2" > restic && chmod 755 restic
""")["steps"]


def check_demons_control(repo, errors):
    """demons.yml's demon job runs its kill test green without the demon before the demon is
    installed, so a red with it is the demon's (n.proof D62): its steps are DEMON_PREFIX, then
    exactly three, each a name and its run alone, the runs KILL_PASS, KILL_INSTALL and
    KILL_FAIL (D75, D80); the workflow holds no job but demon and firmware (D81); the workflow,
    the job, its strategy, matrix and steps hold no key outside DEMON_KEYS, the job's env is
    DEMON_ENV, every matrix row is a DEMON_ROW whose patch and directory exist (D66, D67, D75).
    Read by narrow_yaml, which refuses any form it does not read (D74)."""
    why = "which can let a red control or kill test by (n.proof D62, D67)"
    wf = read_workflow(repo, "demons.yml", errors, "D62")
    if wf is None:
        return
    refuse_keys("demons.yml", "the workflow", wf, DEMON_KEYS[0], errors, why)
    jobs = refuse_keys("demons.yml", "the jobs", wf.get("jobs"), {"demon", "firmware"}, errors,
                       "a job whose demon no control stands beside (n.proof D81)")
    job = refuse_keys("demons.yml", "the demon job", jobs.get("demon"), DEMON_KEYS[4], errors, why)
    env = refuse_keys("demons.yml", "the demon job's env", job.get("env"), DEMON_ENV, errors, why)
    for k, v in DEMON_ENV.items():
        if env.get(k) != v:
            errors.append(f"demons.yml: the demon job's env sets {k} to `{env.get(k)}`, not `{v}` (n.proof D75)")
    strategy = refuse_keys("demons.yml", "the demon job's strategy", job.get("strategy"), DEMON_KEYS["strategy"], errors, why)
    matrix = refuse_keys("demons.yml", "the demon job's matrix", strategy.get("matrix"), DEMON_KEYS["matrix"], errors, why)
    rows = matrix.get("include")
    if not isinstance(rows, list) or not rows:
        errors.append("demons.yml: the demon job's matrix has no list of rows under `include` (n.proof D75)")
    for row in rows if isinstance(rows, list) else []:
        m = DEMON_ROW.fullmatch(row) if isinstance(row, str) else None
        if not m:
            errors.append(f"demons.yml: the matrix row `{row}` is no `{{demon: <node>-D<n>, scenario: Test<name>[/<subtest>][, dir: <dir>]}}` (n.proof D75)")
        elif not (Path(repo) / "tests" / "demons" / f"{m.group(1)}.patch").is_file():
            errors.append(f"demons.yml: the matrix row `{row}` names tests/demons/{m.group(1)}.patch, which does not exist (n.proof D75)")
        elif m.group(3) and not (Path(repo) / m.group(3)).is_dir():
            errors.append(f"demons.yml: the matrix row `{row}` names the directory {m.group(3)}, which does not exist (n.proof D75)")
    steps = job.get("steps") if isinstance(job.get("steps"), list) else []
    runs = []
    for n, step in enumerate(steps, 1):
        step = refuse_keys("demons.yml", f"the demon job's step {n}", step, DEMON_KEYS[8], errors, why)
        runs.append(step.get("run") if sorted(step) == ["name", "run"] else None)
    if steps[:len(DEMON_PREFIX)] != DEMON_PREFIX:
        errors.append("demons.yml's demon job's steps before the control are not check.py's DEMON_PREFIX as written "
                      "(the checkout, Go, host packages, speech models, restic): a step there could install the demon "
                      "or edit kill.sh, a test, GITHUB_ENV or GITHUB_PATH (n.proof D62, D80)")
    tail = runs[len(DEMON_PREFIX):]
    if tail[:1] != [KILL_PASS]:
        errors.append(f"demons.yml's demon job's step after DEMON_PREFIX is not `run: {KILL_PASS}` alone, the control "
                      "before the demon's install: a red with the demon would prove nothing (n.proof D62, D80)")
        return
    if tail[1:2] != [KILL_INSTALL]:
        errors.append(f"demons.yml's demon job's step after the control is not `run: {KILL_INSTALL}` alone (n.proof D75)")
    if tail[2:] != [KILL_FAIL]:
        errors.append(f"demons.yml's demon job has no step `run: {KILL_FAIL}` alone right after the demon's install, "
                      "its last (n.proof D62, D75, D80)")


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
GO_TEST = re.compile(r"\bTest[A-Z0-9_]\w*")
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


def go_tests(repo):
    """{_test.go path: the Test* funcs it defines} under server/, tests/ and firmware/."""
    go = {}
    for d in ("server", "tests", "firmware"):
        for p in (repo / d).rglob("*_test.go"):
            go[p] = set(re.findall(r"^func (Test\w+)\(", p.read_text(errors="replace"), re.M))
    return go


def missing_names(text, repo, go, test=GO_TEST.pattern):
    """(name, which) for each repository path text names (PROBE_PATH's form, a glob or a ..
    among it allowed) that resolves to nothing in the repository (what a .. climbs out to is
    not in it), and each Go test (test's form: Test, then a capital, a digit or _; a trailing
    * names a family) that what the path named before it resolves to does not define: a
    _test.go its own tests, a directory its package's (the _test.go files directly in it),
    any other file none, so a test after a .dart, a .sh or a package's other .go file is
    refused; a test with no path before it is looked up in every _test.go. Only PROBE_PATH's
    form is read as a path: in "app/test/support/a.dart, b.dart" b.dart is not read, and a
    test after it is held to a.dart, which holds none."""
    every = set().union(*go.values()) if go else set()
    root = os.path.abspath(repo)
    ctx = None
    for m in re.finditer(PROBE_PATH.pattern + "|(" + test + ")", text):
        path, t = m.group(1), m.group(2)
        if path:
            ctx, at = [Path(os.path.normpath(p)) for p in repo.glob(path)
                       if os.path.commonpath([root, os.path.abspath(p)]) == root], path
            if not ctx:
                yield path, "is not in the repository"
            continue
        if ctx is None:
            have, place = every, "no _test.go file defines"
        else:
            dirs = {p for p in ctx if p.is_dir()}
            have = set().union(*(go.get(p, set()) for p in ctx), *(v for p, v in go.items() if p.parent in dirs))
            place = f"no _test.go in {at} defines" if ctx and len(dirs) == len(ctx) else f"{at} does not define"
        if not (any(x.startswith(t[:-1]) for x in have) if t.endswith("*") else t in have):
            yield t, place


def check_kill_test_names(nodes_dir, repo, assertions, errors):
    """Every test and path a kill_test names exists: a Go Test* func that what the path named
    before it resolves to defines (missing_names; any _test.go when no path stands before it), a
    quoted test name in a file under app/, an assertion id of the scenario it follows (every word after an A## is one:
    assertions holds (scenario, id) pairs, '*' for a helper's site any scenario reaches), a
    repository path (a demon's patch under tests/demons among them). A kill test that names
    nothing kills nothing: the TP nodes named pseudo-paths such as tests/store/test_rebuild_hash
    that only mapped by convention to a Go func (n.proof D38); an id checked only when it held
    an underscore, against every scenario's, let "A20 deploye" and "A17
    uninstall_ends_every_process" through (n.proof D43)."""
    go = go_tests(repo)
    dart = "\n".join(p.read_text(errors="replace").replace("\\", "")
                     for p in (repo / "app").rglob("*.dart")) if (repo / "app").is_dir() else ""
    for nid, where, text in kill_texts(nodes_dir):
        for name, which in missing_names(text, repo, go):
            errors.append(f"{nid}/{where}: its kill_test names {name}, which {which}")
        for q in QUOTED.findall(text):
            if q not in dart:
                errors.append(f'{nid}/{where}: its kill_test names "{q[:60]}", which no file under app/ holds')
        for sc, ids in SCENARIO_IDS.findall(text):
            for a in re.split(r",\s*", ids):
                if (sc, a) not in assertions and ("*", a) not in assertions:
                    errors.append(f"{nid}/{where}: its kill_test names {sc} {a}, which no assertion of {sc} in tests/acceptance or the app halves is")


def check_seam_drivers(rows, repo, errors):
    """A seam's driver, whatever its status, is read as a kill test is (missing_names): every
    repository path it names is in the repository, and every Go test it names (a trailing *
    names a family of them) is defined in what the path named before it resolves to (a
    _test.go file its own, a directory its package's, any other file none), else in any
    _test.go. A
    seam driven by a test no file defines, or by a file that does not hold it, is driven by
    nothing, and its row still read 'driven'
    (n.store->n.grammar named TestSealVerify, a test no commit held: n.proof D46; seven driver
    texts named files that did not hold their tests: n.proof D84)."""
    go = go_tests(repo)
    for r in rows:
        for name, which in missing_names(r.get("driver") or "", repo, go, PROBE_TEST.pattern):
            errors.append(f"seam {r.get('seam', '?')}: its driver names {name}, which {which}")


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
