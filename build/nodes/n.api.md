# node: n.api

spec: PL-01 … PL-09 (what each screen reads and writes); AG-05 (owner channel, egress); AG-09 (pairing, listener)

## assume
[BINDING] origin: specified
- in: n.loop — thread events, drafts, questions, owner-facing messages, notifications
- in: n.store — read access for projections: day pages, journal, taps, open items, search with per-body counts
- in: n.app — owner messages, audio frames and offline files, taps and notes, signed admin actions, wheel input
- in: n.audio — speech seconds per minute as audio arrives; each offline file's sha256 once it is durable in the blob store

## guarantee
[BINDING] origin: specified
- out: an authenticated API and event stream for the app; owner messages delivered to n.loop as the only owner channel; audio and taps delivered to n.audio; admin actions verified against the device key before they reach anything
- listens only on its own tailnet address (Tailscale's embedded library, state under the root) and a free localhost port; until the tailnet sign-in completes (and in CI) it serves on localhost alone
- an unpaired client receives nothing and changes nothing
- admin actions (standing grants, deploys) require a signature from a paired device key; a bearer token alone is refused
- projections are pure functions of the store: replaying them on a copy gives identical bytes; pages cut at 4 am in the owner's time zone
- a version endpoint reports the commit the server was built from
- the event stream carries notifications for every message the agent starts, and the ribbon's live speech minutes
- each offline file is acknowledged to the app with its sha256 only once it is durable in the blob store

## oracle
type: relational
risk: semantic
fixtures: `tests/api/`; scenarios A02, A03, A14

## metamorphic relations
[BINDING] origin: specified
- MR-1: project the same store twice, in separate processes ⇒ byte-identical pages
- MR-2: change the owner's time zone ⇒ only page cut points move

## demons
- D1: accepts a standing grant with a bearer token alone
  kill_test: tests/api/grant_test.go TestGrantRequiresSignature
  negative_check: seen red (2026-11-27) — grant_test.go:66: a grant with a bearer token alone answered 200 and ran [grant]
  status: killed
- D2: listens on every interface
  kill_test: tests/acceptance A01 (tests/demons/n.api-D2.patch)
  negative_check: seen red (2026-11-27, demons run 45982484950) — listens_localhost_only: listens on *:44049
  status: killed
- D3: a projection reads the wall clock, so replay differs
  kill_test: tests/api/projection_test.go TestPageReadsNoClock
  negative_check: seen red (re-run 2026-11-27) — projection_test.go:31: the page changed with the clock:
  status: killed
- D4: acknowledges an offline file on receipt, before it is durable, so the Omi deletes audio the server can still lose
  kill_test: tests/audio/ack_test.go TestFileAckOnlyWhenDurable
  negative_check: seen red (re-run 2026-11-27) — ack_test.go:63: durable: 200 "535012a99a3f0c312834a9be65e2f968658a259059d589212995b540ac589a5e" kept false
  status: killed

## clauses
- [ADVISORY] origin: derived — Settings → Model's role choice is api.ModelRoute + api.SetRole, the same calls a deployed model switch from the brief makes (n.ops); GET /v1/week items carry `link`, an approved change's hands-on link, which the archive opens with the open circle (kill_test: tests/ops/brief_test.go TestModelSwitchReplayedFirst; app/test/app/test_hands_on_link_test.dart)

## open gaps
- G010 — license choice
