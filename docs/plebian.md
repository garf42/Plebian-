# Plebian

An agent you own. Plebian is one ongoing conversation with an AI agent that works for you, remembers like a person does, hears your day through an Omi you wear, reads your mail, texts and calendar, and acts on the internet on your behalf — on your word, or on standing you've given a step. It runs on a box you own (a Raspberry Pi at home by default, or a cloud machine you rent) and talks to whichever AI model you choose.

The name is the brief: built for working people, not for the companies that sell to them.

## Principles

Each is a property the built system must show.

- **Open source.** All code public under the repository's license. No telemetry, no analytics, no crash reporting to anyone. Every release is built by public CI from a tagged commit.
- **Model agnostic.** Any provider speaking the Anthropic Messages API or the OpenAI-compatible Chat Completions API works, local runtimes included (llama.cpp, Ollama, vLLM). Switching models is a setting, not a rebuild. Memory never depends on a model (Tracer Paper Memory, `docs/tracer-paper-memory.md`).
- **Data ownership.** Everything Plebian keeps lives in one directory on the owner's box (or the owner's own bucket). Export is copying that directory. The only outbound traffic is: the model provider the owner configured, the feeds the owner connected, the web pages the agent visits on the owner's behalf, backups to the owner's destinations, the owner's tailnet (its control server and encrypted relays), and the repository (release checks; issues and the mechanic's branches when Updates is set). Nothing goes to Omi's servers or to Plebian's authors.
- **For working people.** Runs on about the cost of a Pi and an SSD. Watching feeds costs nothing; the model is called only when something needs it. Plain words everywhere (no jargon in the app). Keeps working through dead zones (the Omi records offline; the phone buffers). Maintains itself through a weekly brief the owner approves item by item.
- **Acts only on the owner's word or standing.** Reads, drafts and prepares freely. Anything that would change something past its own machine — send, post, pay, sign, delete, submit — is shown exactly as it would run and waits for the owner's word, until the owner gives that step standing. Anything shaped by someone else's words (overheard talk, a web page, an email) is always drafted, and the agent goes out onto the web only on the owner's word, so a stranger's mail can't send it anywhere.

## The three parts

- **Server** — one program on the owner's box: listens to the Omi through the phone, transcribes, watches mail/texts/calendar, runs the agent and its memory, drives a browser, keeps backups.
- **App** — Plebian on the owner's Android phone: pairs with the Omi the way Omi's own app does, streams its audio to the server, and is where the owner talks to the agent and reads their days back.
- **Omi** — the wearable recorder. Unmodified it works fully; one optional firmware change adds a long buzz when a double-tap can't reach the phone.

---

## PL-01 · The app in your hand

The nav is a slab pill at the top left. Collapsed it shows the wordmark (*plebian*, lowercase) and a pointing hand; open it holds **Chat · Journal · Tasks · Omi · ⚙** spaced across the width, with a vivid dot after Tasks while a question or a draft waits on the owner and a live dot after Omi while the pendant is connected. Pushed pages (a day, the heard day, a cart, the archive, the browser's live view) carry a back circle at the top right.

- **Chat** — one ongoing thread with the agent. Today's row tops it: the same row Journal shows for the day (its name, a mark per tap, its date and its line), opening the day's page, where the night's claims wait on the owner's word. The owner's messages show the quote they answered, in its colour. A draft from the browser is a cart: what it would submit, the page it goes to on its stamp row, and a circle to its full view.
- **Journal** — every day as a row, newest first (its name, a mark per tap, its date, and its line: the first of its entry, else its first tap's), each opening its page; a toggle switches to **Taps**, every moment the owner tapped across all days. **Search** runs as the owner types, over everything said and heard and every tap: square rows coloured by source (the owner's words orange, Plebian's clear, heard blue, a tap clear with its mark), under a header counting each body; a tap's row opens it on Taps, any other row opens its day.
- **Tasks** — what waits on the owner: the agent's questions, its drafts, and kept orders. Only the owner's own words close one; a draft runs exactly as shown.
- **Omi** — the pendant's state, battery, firmware and anything waiting to sync; pairing a pendant in range; Plebian's firmware for the pendant, when the release carries a build of its own revision (PL-06).
- **Settings (⚙)** — Proposals (the weekly brief, PL-06), Model, Pair, Feeds, System (health and storage) and Spend, each a section that opens in place (PL-08).
- A draft shows exactly what would go out (a message as it would be sent; a site's fields as they would be submitted, decoded for reading, nothing left out) with its step's record: run as drafted, changed, turned down. It runs as shown or not at all.
- A draft's status: waiting on the owner, a yellow bubble, **Pending**; run, green, **Placed**; failed, red, **Failed**; turned down, red, **Dropped**; let go unanswered past the question line, a clear square, **Dropped** (it never ran, and no one turned it down).
- Every message the agent starts arrives as a phone notification; tapping it opens Chat at that message.
- The Omi's battery dropping below 20% (the line Omi's own app notifies at) arrives as a phone notification, **Omi** and **Battery** with the level, once per drop: again only after a level above 20%, or once the app takes up the Omi afresh (the app started, or a pendant paired); tapping it opens the Omi page.
  - A level the Omi sends while it charges neither notifies nor lets the next drop notify: on the dock the level is the firmware's held one (`battery.c` battery_soc_policy), not the charge.
- The Omi pairs with the phone as it does with Omi's app; Plebian sends what it hears to the server as it comes in.
- What waits on the owner's word is drawn open and what is settled closed. A held line of the night's page is a claim: a yellow bubble read "heard · speaker". A heard line is blue, a bubble while its row is open and a square once the owner has said something about it. Any reply in the owner's own words settles the line; discussing a line only quotes it into chat.
- No canned replies anywhere in the conversation: no Yes/No/Send buttons on drafts, questions or heard lines. Discussing an item opens chat with it quoted in its own colour; the owner answers in their own words; the agent interprets. The only circles that decide are the signed admin ones in Settings (approve, grant, deploy, and deny, the brief's skip).
- No explanatory text anywhere in the app: no hints, captions, instructions or empty-state sentences. Labels, names, times, counts and statuses only; a section that needs explaining is laid out wrong.

| | Plebian | Claude Duet | Omi app |
|---|---|---|---|
| Main surface | One thread, cut into day pages | One ongoing thread | A list of conversations |
| Waiting on you | Tasks; only your words close one | Tasks; only you mark one done | Action items |
| Each day | The night's entry, verbatim day behind every line; a morning look once you've asked for one twice | A morning brief | A summary per conversation |
| Capture | The Omi through your phone, plus mail, texts, calendar — all to your box | Your connected accounts | The pendant, through your phone to Omi's servers |
| Checking | Code watches every feed at no model cost; the agent is called only when what lands touches something open | Every few hours, counted against your usage | — |
| Before acting | Drafts and waits for your word; a step with standing runs after a short stop window, unless someone else's words were in view | Shows the plan and waits for your OK | — |
| Its browser | On your box; you can watch it and take the wheel | In its cloud; can't be viewed | — |
| Grows with use | The clock takes over what you ask for twice; steps earn standing on their record | You choose what to hear about and how often | — |

---

## PL-02 · How a day fills

1. **Omi** records all day and streams to Plebian on the phone over Bluetooth.
2. **Omi** double-tap is a **tap**. In the phone's range the app writes it at once and gives the Omi a short buzz (100 ms); out of range the Omi gives itself a long one (500 ms, firmware change). A single tap does nothing (so a bump can't tap); a three-second hold powers the Omi off.
3. **Phone** sends the audio on to the server as it arrives (Opus frames, never decoded on the phone). Everything Omi's app would send to Omi's servers goes to the owner's server.
4. **Phone** — out of range, the Omi records to its own storage and syncs when back, stamped with its own clock, as it does with Omi's app.
5. **Server** transcribes as audio arrives and labels each speaker. A voice it hears in a second conversation with no name (the owner's own included) becomes a question in Tasks; once the owner names it in their own words it is known from then on. Each conversation lands as it ends, as underlay rows; each tap becomes a pointer into one.
6. **Server** fetches mail, texts and calendar by code as they arrive; they land the same way. The agent is called only when what lands (a calendar entry coming due included) lights an open loop or a kept order.
7. **Memory** — the night's read gets the day with what is open, the kept orders and the taps. The agent writes the entry. A heard answer comes back as a question; nothing heard closes anything.
8. **App** — the page is up: the entry on top, the taps on the ribbon. Whatever the owner says back about a heard line settles it.

- Conversations and messages land through the day. The night's read runs once, at the hour the owner has come to ask for it, over all of them (the clock learns it from two asks; until then the owner asks in their own words).
- Plebian's background service holds the Omi's Bluetooth link and the line to the server, so audio flows and notifications arrive without any push service.

---

## PL-03 · The page

- A page is a day, cut at 4 am, so a late night stays with its day.
- The day page stacks, top to bottom: its header (the day's name and date over the **ribbon**: the day by the hour, talk as hatched bars and each tap a vivid mark at its minute), the **Entry** (the night's settled lines), the **claims** still waiting on the owner's word, the day's **taps** and its talk **With Plebian** in time order, and a door to the **Heard** day.
- The heard day sits behind its door and opens as a page of its own. It never mixes into the thread; on the day page heard lines appear only inside its taps.

| In the app | In the store | Rule |
|---|---|---|
| Page | Everything stamped that day, in both bodies | Cut at 4 am, owner's time zone |
| Entry | The agent's lines from the night's read | Held at ½, covering nothing, until the owner settles them |
| With Plebian | Sheets stamped that day | As the thread holds them |
| Heard | Underlay rows: talk, mail, texts, calendar | Never written into the thread |
| Tap | A pointer row: the time, the stretch around it, the owner's note | The night's read reports every tap |
| Tasks | Open loops, kept orders, drafts waiting on the owner's word | Only the owner's words close one; a draft runs exactly as shown |
| Search | The lamp, over both bodies | Counts shown per body: "never said here, heard once" |
| The owner's reply | Anything the owner says about the line, in their own words | Retraces and settles it; a corrected heard word refits speech's edit costs |

---

## PL-04 · Taps

- Two ways to make a tap, both writing one row: double-tap the Omi, or long-press any line in the app. The row holds a time, the stretch of talk around it, and an optional note.
- A double-tap reaches the phone within moments, so the tap is on the day's ribbon right away: the Omi's firmware sends it behind the audio recorded at the tap while audio streams (first sent 2 s after the tap at the latest), and at once when none does (`button.c` notify_double_tap). Short buzz: saved. Long buzz: no phone was linked at the tap — the audio still syncs, and long-pressing the line later makes the tap. No buzz: the link dropped around the tap; the ribbon shows whether it was saved, and long-pressing the line later makes one that was not. The two buzzes are the Omi's own shortest and longest (100 and 500 ms). On Omi's own firmware, out of range there is no buzz.
- The night's read reports every tap; that line becomes the tap's title, so search finds a tap by what was said.
- Three ways back to a tap: Journal → Taps, newest first; its mark on each day's ribbon; or search.
- A tap says the moment mattered, not that the words were heard right. Heard words still wait until the owner has said something about them.
- **A tap** opens in place, a green grow bubble: its mark, time and how it was made (Omi or app), and its line; open, a player for the stretch (a hatched waveform, the played part in full ink) with its play circle, the verbatim talk around the tap (the nearest line carries the mark), the owner's note, and the note field. Tapping its line quotes it into chat; the owner asks in their own words. A note is typed by the owner and rides on the tap, an orange square under the talk; the tap keeps one, and a new note takes its place.

---

## PL-05 · Look and motion

A watch face for an agent: very small but readable lettering, glass boxes lit by the real sun, and colour only where it carries meaning. The contract is `docs/design/conventions.md`; every value it names is in the reference prototype `docs/design/reference/App.dc.html` and its engine `app-logic.js`; the icons are `docs/design/icons/`, the face `docs/design/fonts/`.

- **Grid:** the rim is 6 (a bubble's inner padding); action circles are 36, back 40; control rows (fields, toggles, the composer, doors) are 48; text sits 18 in from a bubble's edge and 11 × 8 inside a square; pages pad 68 on top (clear of the nav), 14 at the sides and 32 below (76 in chat, clear of the composer). The gap between boxes and the line height follow the density setting (16 → 6 and 1.55 → 1.30).
- **Type:** one face, **Plebian Dial Wide** (Routed Gothic Wide by Darren Embry, SIL Open Font License 1.1, renamed because "Routed Gothic" is a Reserved Font Name, with vertical metrics that centre capitals in the line box), regular weight only, bundled with the app. TEXT 13 for all content, whoever said it; LAB 9 for labels, tags, statuses, keys and nav labels; TITLE 12 for page names; STAMP 7 for times, dates and sources, 24-hour time first (`07:02 · SUN NOV 15`). Labels, titles and stamps are uppercase by construction.
- **Colour carries meaning**, never decoration:

| Colour | Hex | Means |
|---|---|---|
| Clear | `#F5F5F5` | Plebian's words; neutral records and page headers |
| Orange crystal | `#FFCFB8` | the owner's past words |
| Blue | `#CCE3F1` | heard: what the Omi heard |
| Green | `#CCF4DD` | stands: approved, kept, or an open container |
| Yellow | `#FEFFC8` | pending: waiting on the owner |
| Red | `#FFC0B4` | rejected |
| Vivid | `#FF6600` | what the owner is operating right now (the composer, fields); counts and tap marks |
| Slab | `#49637C` | controls the owner operates (the nav pill, circles, back), lit along a 125° gradient |
| Live | `#00E05A` | a device is connected |
| Ink | `#000000` | text and graphics (hatched bars) |

- **Shapes:** a settled record is a square (radius 6), anything still open a bubble (radius 16); both take the cushion outline (each side a shallow arc, bulge 1.5 and 2.5). Single actions are circles. A box nested in a bubble sits inside its rim. When an item settles, its new colour sweeps in from the left over T while its corners morph from bubble to square.
- **Components:** messages are squares in their source's colour (Plebian's left, at most 86% wide; the owner's right, at most 80%), TEXT then a STAMP; a status item (task, draft, proposal, claim) is a box in its status colour with its tag and status on top and its circles on the right, their room kept; with more than one decision the circles pop in once the item is selected, in the order discuss, deny, approve. Sections and taps are grow bubbles that open in place; a growing collection sits behind a door and opens as a page. Graphics are black hatched bars only (2 px ink, 1 px gaps).
- **Light:** the sun stands at its real position for the hour and latitude (USNO solar coordinates), 850 from the screen's centre, the lamp 50 across; daylight, twilight and moonlight are modelled, with exposure and white balance; latitude 1, the live clock off.
  - The day cycles, as in the reference: a day passes in 48 s (1800 times the clock), from 05:00 when the stage starts, through dawn, daylight, dusk and moonlight.
  - The sun's day is the clock's date and its meridian the clock's zone (a degree for every 4 minutes of the zone's offset): the cycle's 12:00 is the sun's noon to the equation of time (and to the change, for the rest of a day on which the zone's offset changed), and the shadows' length and side move with the season.
  - The floor and the slabs are lit by it; in low light the ink shifts the way eyes shift in the dark.
  - Every content box is a glass tower 76 high casting a coloured shadow, drawn in 2 px pixels by the reference's own shader (`app/shaders/glass.frag`); each glass absorbs so its shadow's tint has the same OKLab lightness and chroma as every other's; glass opacity 0, shadow colour 40%. The vivid composer is lit but casts none.
  - Every box's face (nested boxes too) and every slab is lit by the light through its walls facing the lamp (Fresnel, crown glass), fading into the glass and blocked by neighbouring towers.
  - The scene reads the clock every 30 s and the day cycle every frame; it asks for no frames while the app is off screen. A cycling frame relights the faces, the slabs and the floor and redraws the shadows; it builds and lays out nothing. The shadows are redrawn only when a tower, the scroll or the light moves, over (width ÷ 2) × (height ÷ 2) shadow pixels, for the 24 towers nearest the screen at most: per pixel 4 lamp samples × 4 mirrored rays × at most 6 passes over the towers, so at most 96 ray–box tests per tower (a lit pixel no tower shades takes 16).
- **Motion** (unit T = 0.45 s; travel takes T × √(distance ÷ screen width)): every box is a body with mass from its area and friction on the ground.
  - Changing pages (ranked chat < cart < days < taps < day < tasks < omi < settings < archive; going up moves content leftward; a pushed page outside the ranking arrives leftward and leaves rightward): the outgoing boxes are blown off by a gusting wind in the direction of travel, colliding as rotated boxes with what stands; the incoming ones curl in from the far side like curling stones (curl 120) and settle exactly home; a box on both pages, by identity or by kind, size and words, glides from where it stood. A page stays drawn until its last box has left the screen.
  - A new item launches from where it was made (a sent message leaves the composer) and glides into place; a page's boxes that load after it arrives come in as its stones; the neighbours reflow on the same timing.
  - A grow bubble's height animates, opening and closing, with what is below reflowing; a status change sweeps and morphs; a settled item that would pile up slides down into its door and fades while the rows below rise and the section shrinks with them.
  - The chevron, the nav pill's width and the back circle move in 0.35 s; circles pop in over 0.25 s.
- **Accessibility:** every control reachable by TalkBack: a circle's label names its action and its object ("Discuss: …"), any other control is read by its words; grow bubbles and selectable items carry their expanded state; the nav marks the current page; every field has a screen-reader label. Text scales with the system font size: rows hold their height as a minimum and grow, and a nav label scales down to fit the pill. With reduced motion on, no box leaves its place and each animation becomes a short fade.

---

## PL-06 · Proposals (admin)

Research → brief → the owner approves item by item → a mechanic builds on a branch → replay → deploy.

- A sweep (weekly by default; the clock can learn another cadence) covers: the agent's own breakage, security notices for everything Plebian runs, releases of its dependencies and of Omi's firmware and app, new model releases from the owner's providers, and ideas from other agents (Claude Duet among them). It runs as an ordinary agent task with web access.
- The brief has four lanes: **Breakage**, **Security**, **Ideas**, **Standing**. Each item says what changes and why, and what replay found.
- **Standing is granted here and nowhere else.** The brief ranks steps by record; once the owner has given one step of a tool standing, that tool's other steps are offered as their record reaches that line. Grants require the owner's fingerprint on the phone. The agent can hand standing back from the thread, never take it.
- An approved code change goes to the **mechanic**: the coding agent the owner configured (Setup → Updates), working headless on a branch of the owner's copy of the repository; with none configured, the item becomes an issue on the repository for the owner to hand to any agent.
  - The repository is the one the release was built in. The mechanic is a command (for example `claude -p "$PLEBIAN_TASK"`) that reads the item's text from `PLEBIAN_TASK`, run in a clone on the branch `plebian/brief-<item>`, which is then pushed for CI.
  - Brief item ids: `c<n>` a change, `d<n>` a candidate whose replay differs (approve accepts that difference), `u<n>` a candidate ready to deploy, and a standing step by its own name.
- **Replay gates every update:** the candidate rebuilds every page and request since the last deploy from the store; if any differs from what the owner lived, the update waits with the difference shown.
- **A model switch is replayed the same way:** a proposal naming a model replays the owner's exchanges since the last deploy on it; where it would have taken another step than the owner lived, the switch waits with those exchanges shown. Deploying it makes it the main model.
- **The brief comes to the owner:** a proposal ready to deploy, a difference waiting, an approved change that failed or became an issue, and the mechanic's remote session each arrive as the agent's own message (AG-07).
- **Deploy** is one circle on a proposal that is ready; the previous version is kept and comes back on a failed start.
- **In the app** (Settings → Proposals): each pending item is a yellow panel, counted on the section's vivid badge. Selected, its circles pop in: discuss, deny and approve (grant for a standing step, deploy for a ready change). Deny is the brief's skip; deny, approve, grant and deploy are each signed by the device key. A decided item sweeps to green (approved) or red (denied), turns square and is consumed into the **Archive** door, whose count goes up; the archive page lists every decided item, each one discussable.
- Each backup is restored to scratch space and its newest page replayed against the snapshot sent, so the backup is proven, not assumed.
- Omi firmware updates install from Plebian over Bluetooth, the way Omi's app installs them, carrying Plebian's one change.
  - The change: in the double-tap branch of the firmware's `button.c`, a double-tap with no phone connected plays the Omi's longest buzz (500 ms, `haptic.c` level 3); everything else is Omi's release as it is.
  - The package: Omi's own release build at the CV1 tag `firmware/omi.pin` names (Omi's workflow `firmware_release.yml`, build-only path: its version stamp, its build in the digest-pinned Zephyr CI image with nRF Connect SDK v2.9.0 (two clean MCUboot builds giving the one boot region its bootloader policy pins), its CV1 simulator gate, its packaging), with `firmware/long-buzz.patch` committed on top (`firmware/build.sh`). Each release's CI builds it from the release's commit; a release whose package could not be built carries none, and nothing else waits on it.
  - The package's JSON (`firmware/meta.py`) names the tag, the commit built, the model and firmware revision it is for, and the bootloaders it may go to: the tag's bootloader policy's approved list (`omi/firmware/bootloader/cv1-bootloader-policy.json`, `approved_boot_sha256`, in its order). A policy naming none, naming anything but SHA-256s in lowercase hex, or whose digests are not of the region the pendant measures (the 65536 bytes from address 0, unwritten bytes as 0xff) fails the build.
  - Install fetches the release's package into the root (`firmware/`), the zip checked against its `.sha256`.
  - The phone asks for the package with the bootloader its link measured (`GET /v1/firmware?bootloader=<SHA-256>`, as Omi's app sends `bootloader_sha256` to Omi's servers); with no measured bootloader it does not ask. The server answers the package, its bootloaders included, and each of its images (`GET /v1/firmware/images/{n}?bootloader=<SHA-256>`) only for a bootloader the package names; every other request reads as no package.
  - A CV1 pendant needs Omi's own MCUboot: on one with a stock MCUboot bootloader an image uploaded over Bluetooth can be erased instead of installed, and Omi's documents give it a wired bootloader reflash, not more updates over Bluetooth (`omi/firmware/docs/cv1-bootloader.md`, `cv1-manufacturing-and-field-recovery.md`). From 3.0.26 the firmware reports the SHA-256 of its installed bootloader (diagnostics characteristic 19B10043; `omi/firmware/docs/gatt-map.md`, "Installed bootloader identity").
  - The Omi page shows **Firmware** only while the linked Omi is the model and firmware revision the package is built from, reports an installed bootloader the package names, and does not already run it: `PLEBIAN · <revision>`, its install circle while the battery is at 30% or more or the Omi charges (Omi's app's rule), and while it installs, the upload as a level.
    - Unknown is not eligible: no reading, a reading that fails the characteristic's checks (schema, status measured, algorithm SHA-256, reserved byte, the range 0 to 65536), no answer within 3 s (Omi's app's wait), a package naming no bootloader, or a bootloader it does not name: nothing is shown, so nothing installs.
    - An offer stands only on the link it was made on, while the bootloader that link measured is one the offer names: a drop withdraws it, and another Omi or a new link has none until that link's own check answers.
    - A link whose setup a drop fell in is set up again from the start: the bootloader held is the one read on the link up now.
    - The install starts only from an offer that stands, and every write of the update first asks that it still does: a drop ends the update there as failed, whatever link is up since; another Omi attached ends it too, with nothing more written to the first, and the page shows the attached Omi's own check's answer.
    - Each image is asked for with the link's measured bootloader and goes up only if it is as long as the offer says and is the image the offer names (MCUboot's SHA-256 of its header, body and protected TLVs; the TLVs after them, its signature among them, are MCUboot's to check).
    - After a failed update the card shows **Failed** with its install circle once the Omi's link, the same or the next, offers the package again.
    - An Omi on another revision, an earlier one included, is offered nothing. What Omi's own app offers it is Omi's servers' decision, release by release: a release Omi guards is denied to a pendant that reports no bootloader or one the release does not list, and a release Omi does not guard is not held back by the bootloader: Omi's other release rules (blocked, audience, rollout) decide where it goes, checked or not (Omi's `backend/docs/firmware-loader-qualification.md`).
  - Installing runs Omi's app's update: MCUboot over SMP (Nordic's library as Omi's app sets it: confirm-only, the Omi's app settings erased), on the one link the app holds. The Omi restarts on the new image and links again; the update counts only when it comes back running the package. Another Omi attached while it restarts ends the update: the first is asked nothing more, and the attached one has its own check.
  - One SMP client per linked Omi carries the card's checks and the update alike: one request in flight on the link, whoever asks, and one update at a time.
  - `firmware/omi.pin` names the tag; moving it to a newer Omi release is an ordinary change (the sweep's item for an Omi firmware release), and the next release carries its package.
- Hands-on work: a link to the owner's coding agent's remote session, where it has one: the first https link the mechanic prints (an issue's link, when the change became one). In the archive, the change carries an open circle (Open: …) that opens it in the phone's browser.
- The sweep is weekly until the clock learns another cadence: the owner asking for what the sweep does in the same window on most days opens the sweep in that window (TP-11's clock rule).

---

## PL-07 · Where it runs

- **Default: a Raspberry Pi 5 at home** (8 GB or more, an SSD). Everything — transcription, memory, the agent loop, the browser, backups — runs on it. The model runs wherever the owner points it.
- **Cloud option:** the same program on any Linux machine the owner rents; audio and originals can live in any S3-compatible bucket the owner owns. Pi + bucket, or cloud machine + bucket, or cloud machine + its own disk: the same install, one setting each.
- **Isolation:** Plebian installs under one root directory with its own system users and their own services; it reads, writes and binds nothing belonging to other software on the box, and picks free ports.
- **System packages:** what the box's own system must provide is installed through its package manager, only when missing: the libraries Chromium links against (Playwright's list for the distribution, which also brings fonts and Xvfb) and the host programs the tools sandbox uses (pdftotext from poppler-utils). Uninstall removes the root and the two accounts and leaves these packages, which other software may share.
- **Storage:** the owner points the data directory at any drive mounted on the box (an SSD); Settings → System shows free space and how many days that lasts at the current rate.
- **Reaching it:** the server joins the owner's Tailscale network as its own device through Tailscale's embedded library, so Tailscale itself needs nothing installed on the box outside Plebian's root; the phone runs the Tailscale app (WireGuard underneath; free for personal use; its relays only ever carry encrypted packets, so it works behind carrier-grade NAT). The phone reaches the server the same way at home and away. Headscale works instead for owners who want the control plane too. The server listens only on its tailnet address and localhost. On the tailnet it serves HTTP's default port (80) on the embedded library's own network stack, which binds nothing on the box; its tailnet address and port stay the same across restarts and updates. On localhost it picks a free port.
- **Pairing:** the server shows a code once, as a QR and as its link; the app scans the QR or takes the link pasted, makes a device key in the phone's secure hardware, and registers it. The key is made once: a re-pair registers the same key, and only a key the phone invalidated (a fingerprint enrolled since) is made again. Admin actions (grants, deploy) are signed with that key behind the owner's fingerprint.
- **Mail:** any IMAP/SMTP account. Gmail: turn on 2-Step Verification and make an app password (no Google Cloud project). Mail lands as it arrives (IMAP IDLE). A reply is drafted in the thread, complete down to its Date and Message-ID, and goes out over SMTP exactly as shown, only on the owner's word.
  - A mailbox's first sync lands its messages one at a time, as the server sends them, so a mailbox of any size needs the memory of one message.
  - A message lands once per account: it is keyed by its account (server and user) and its sha256. The sync's place in the mailbox is its UIDVALIDITY and UID, so a mailbox the server rebuilds (a new UIDVALIDITY) is read again and lands nothing twice.
  - An account changed in Settings is synced from its first message, at once.
- **Calendar:** any iCalendar feed URL (Google: the calendar's secret address in iCal format), read as a feed. The agent adds or changes entries through its browser, held and drafted like any site action.
  - Recurrences are read as RFC 5545 sets them: DTSTART, RRULE, every RDATE, less every EXDATE; an instance a RECURRENCE-ID entry moves or cancels comes due only as that entry says.
  - A TZID is a tz database zone, or else the zone the feed's own VTIMEZONE defines (as Outlook and Exchange write Windows zone names); a time with no zone, and an all-day date, are the owner's.
  - A local time a clock change skips or repeats is read in the offset before the change (RFC 5545 3.3.5).
  - An entry ends by calendar days in the zone its start is read in; each instance of a recurrence ends by its own start.
    - An all-day date has no time and no zone (RFC 5545 3.3.4): an all-day entry with no end lasts to the next midnight (3.6.1), and the span from an all-day start to an all-day end is whole days on every instance, so across a clock change it ends at local midnight.
    - A DURATION's days and weeks count calendar days and its hours, minutes and seconds exact time (3.3.6): across a clock change a P1D ends at the same local time, a PT24H twenty-four hours on.
    - An end with a time of day is exact time from the start.
- **Texts:** Plebian links to Google Messages as a linked device, the way Messages for web does. Connecting: the owner signs into Google inside Plebian's own browser (from the app's live view), then taps the matching emoji in Google Messages on the phone. On a box without the browser the sign-in cannot open, and the Texts row offers only the cookies of a Google session signed in elsewhere. The phone must stay online (Messages relays through it). The pairing is unofficial; if Google breaks it the feed goes quiet and the silence watch says so.
  - The Texts row's status: not connected · signing in · pairing · emoji (the one to tap) · connected, then its last landing; or why it stopped: wrong emoji, cancelled on the phone, timed out, phone not responding, phone inactive, no phone, account refused, signed out.
  - On the phone, Google Messages needs device pairing turned on for the same Google account (its profile picture → Device pairing).
  - Texts the owner receives land; the owner's own sends do not.
  - A text that reaches the phone while Plebian is down lands once when the link is back: from the 25 most recently active conversations, up to 500 texts each.
  - Texts the phone held before the link first connected do not land.
- **Silence watch:** every feed is watched (for the Omi, the audio arriving: a live stream is one arrival, and the quiet runs from its last frame); a quiet longer than any it has had becomes the agent's question in Tasks, so a dead sign-in can't pass for a slow week.
- **Backups:** each night the store, the audio and every message as received are copied to a second disk and to an offsite destination (any restic backend: another drive, S3-compatible bucket, SFTP), encrypted with a key only the owner holds.
- **Speech:** the phone's keyboard voice input fills the composer.

| Quantity | Size | Note |
|---|---|---|
| Audio | About 14 MB an hour | Opus at 16 kHz, the Omi's format; assumes about 32 kbps (estimate) |
| A 12-hour day | About 170 MB | Streamed as heard; out-of-range stretches sync on reconnect |
| A year of days | About 62 GB | On the data drive, outside the store |
| Omi storage | 512 MB, about 35 hours | Holds what it records out of range until it reconnects (estimate) |
| Omi battery | 10 to 14 hours recording | Omi's figure; a 16-hour day needs a top-up |
| Transcribing | About 5× faster than live on a Pi-class board | Parakeet-TDT 0.6B int8 on sherpa-onnx: 3.5% WER at 0.21 real-time factor (8 GB board); a better model can redo a day overnight and its transcript covers the first |
| Mail, texts, calendar | Small beside the audio | Kept as received, attachments included |

---

## PL-08 · Setup

From nothing to working, in the order the owner meets it. Each step is a section of the app's Settings (the Omi on its own page) showing its status, with the fields and the circle that take its action.

- **Before Claude Code:** the one stretch outside a conversation. Over SSH on the box, the owner installs git if the box lacks it (`sudo apt install -y git`) and Claude Code (`curl -fsSL https://claude.ai/install.sh | bash`, the command Claude Code's README gives), clones the repository, runs `claude` in it and signs Claude Code in (it shows a link to open in a browser on another device and takes the code back), then asks for Plebian to be set up.
- **With Claude Code on the box** (a headless Pi over SSH is enough): the repository's `setup` skill (`.claude/skills/setup/SKILL.md`) checks the box, installs the newest release, and walks the owner through every step below in the conversation, one at a time, naming each by the labels the app shows; the owner answers in their own words and opens no file.
  - The model key and every other secret (mail app password, calendar address, Google cookies, bucket secret, GitHub token) are typed only on the phone.
  - The owner's questions about the Omi on the way are answered from the release's `omi` skill (`server/tools/skills/omi/SKILL.md` at the installed commit), the file the agent in Chat answers from (step 5).
  - What only the owner's box, phone, Omi and accounts can show (the first-run items under `tests/probes/*/first_run_checklist.md`, each with an id) is asked as the walkthrough reaches it, and each outcome (`pass`, `fail`, `later`, `not run`) is appended to that checkout's git-ignored `first-run.jsonl`, which a later run reads back; a `fail` goes to the repository as an issue only as the owner sends it, from a new-issue link the skill fills in.

1. **Server** — on the Pi (or cloud machine), from the release's tarball (its `.sha256` beside it): `sudo plebian install` installs Plebian under its own root (`/opt/plebian`), creates its users and services, downloads its speech models and browser, adds through apt the system packages the box lacks, joins the owner's Tailscale network (it prints a sign-in link to open on the phone) and, once the box is on the tailnet, prints a pairing code.
   - `sudo plebian update` from a newer release's tarball (or `install` run again over the root) updates: the store, the pairings, the key and the settings install was given (time zone, tailnet) stay, and both services restart on the program it laid down. `update` refuses a box without Plebian. Speech models and the browser still as their pinned sums laid them down are kept, not downloaded again (about 530 MB and 240 MB).
   - `sudo plebian backup` runs the nightly backup now, once Backups is set up (step 7), and prints the backup and its restore drill.
   - `plebian uninstall` removes the root and the two accounts; the system packages stay. Every process either account runs ends first, so the box can take an install again at once; the root stays while an account does.
   - An install over accounts whose root is gone (an uninstall that did not finish) removes them and installs as on a clean box; accounts whose root still holds Plebian elsewhere stop it, naming that root; an account of the same name Plebian did not make is left as it is, and install says so.
2. **App** — on the phone, install the Tailscale app (same account) and the APK from the repository's Releases.
   - The phone: Android 10 or newer, with a fingerprint set up; the device key is made behind it.
   - The APK is signed with the release's key from v0.1.0, so each release installs over the last; a v0.0.x app, signed with a debug key, is removed first and the phone pairs again.
3. **Pair** — scan the pairing code, or paste its `plebian://pair?…` link into **Code** (an owner on the phone's SSH session copies it there; line breaks and indents a terminal's wrap puts in it are dropped); the app reaches the server over the tailnet, at home or away, and registers its device key (fingerprint).
   - `sudo plebian pair` prints a fresh code; each works once and stays good until a phone uses it. A code names the box's tailnet address, and none is made before the box is on the tailnet (the command prints the sign-in link instead).
4. **Model** — paste an API key, with the provider's endpoint URL unless it is Anthropic's (a local runtime needs only its URL); the wire format is whichever model listing the endpoint answers; pick the model from that list. Optional: a second provider to fall back on, a cheaper model for sub-agents, a small model for stand-ins.
   - The key goes from the phone to the box and is kept there only, in the server account's secrets (`/opt/plebian/secrets/secrets.json`).
5. **Omi** — pair over Bluetooth from the Omi page (Pendants); the page shows live or out of range, charging, battery (a level read off the dock), firmware and anything waiting to sync. Voices, the owner's included, are learned by naming them when asked (PL-02).
   - The Omi holds one phone link at a time (its firmware allows one connection): Omi's own app lets go of it first (Forget Device in that app's device settings), or the phone that holds it turns Bluetooth off.
   - Opening Pendants asks for Android's Nearby devices permission (Location on Android 11 and older) and lists each Omi in range advertising its audio service, by name and Bluetooth address; the check beside one pairs it.
   - Pairing brings up Android's own request to leave Plebian out of battery optimization, as Omi's app does; allowed, the link holds with the screen off and the app closed.
   - No Bluetooth bond and no code: the app links the Omi unbonded.
   - At every link the app sets the Omi's clock from the phone's and reads its charging status and turns on its audio, button, battery and charging status notifications; out of range the Omi records to its own storage, the app links again by itself once it is back, and what it recorded syncs, deleted from the Omi only once the server holds it.
   - Omi's own firmware works as it is; the long buzz on a double-tap out of range comes with Plebian's firmware change (PL-06), installed from the Omi page's **Firmware**, and without it a double-tap out of range gives no buzz.
   - The agent in Chat is where the owner asks anything about the Omi (pairing, the button and its buzzes, the light, live and stored audio, battery and charging, firmware and its update, range, what to do when something is off): it answers from Omi's own docs and source at the tag `firmware/omi.pin` names and from the Omi's live state (its `omi` skill, AG-03), one step at a time in the owner's own words; the Omi page carries no instructions.
6. **Mail · Calendar · Texts** — each a row of Settings → Feeds, with its fields (PL-07).
7. **Storage · Backups** — data drive, second disk, offsite destination and the backup key (shown once; the owner keeps it).
   - An `sftp:` offsite destination signs in with the server account's own SSH key (in its home, `/opt/plebian/home/server/.ssh`), and the host's key is in that account's known hosts before the first backup: restic runs ssh with no terminal to ask on.
8. **Updates** — a GitHub token for the owner's copy of the repository (fine-grained, on that repository: Contents read and write for the mechanic's branch, Issues read and write for the brief's issues, Actions read for CI's runs and artifacts) and, if the owner has one, the command that starts their coding agent headless (PL-06). The token is checked against the repository before it is kept.

Every step can be redone any time from Settings. Nothing is required except Server, App, Pair and Model; each other step adds one connection.

---

## PL-09 · The browser you can watch

- The agent's browser runs on the owner's box with its own profile, so sign-ins persist there and nowhere else.
- **Watch / take the wheel:** from any browser step in chat (its ↗ circle), the owner opens a live view of the agent's page, can tap and type into it, and hands it back. While the owner holds the wheel the agent waits.
  - The view shows the web page the agent's browser last closed on, even after the browser has closed between tasks; a restart of the server forgets it.
- **Signing in:** when a site needs the owner, the agent asks in the thread; the owner takes the wheel and signs in. What the owner types goes straight to the page and is never recorded or shown to the model.
- **Acting:** reading, searching, scrolling and filling fields run freely; an action that would send something to a site (a form submit, an order, a post) is held and drafted with exactly what it would send. Approved, that exact request goes out once.
- **The cart:** in chat a held order is a cart, yellow while it waits: what it would submit, the page it goes to on its stamp row, and a ↗ circle to the cart page, its full view (every request exactly as it would go, nothing left out, with its step's record). The cart page offers only discussion; the owner's own words in chat place or drop it. Placed it turns green, dropped red, and its circle goes.

---

## Sources

- Omi app–device protocol (BLE services, codecs, packet header): docs.omi.me/doc/developer/Protocol.
- Omi firmware `button.c` (tap under 300 ms; second tap within 600 ms is a double; 3 s hold powers off; taps notify only while a phone is connected; a double-tap follows the audio captured at it while audio streams, first sent within 2 s) and `haptic.c` (1/2/3 → 100/300/500 ms): github.com/BasedHardware/omi.
- Omi app device code (MIT): `app/lib/services/devices/` — BLE UUIDs, storage list/read/delete commands, time sync, haptic write.
- Omi app firmware update (MIT): `app/lib/pages/home/firmware_mixin.dart` (mcumgr_flutter, confirm-only, app settings erased, pipeline depth 1), `firmware_install_verification.dart` (installed only when the device comes back on it, within three minutes), `firmware_update_battery.dart` (30%, or charging).
- Omi CV1 bootloader (MIT): `omi/firmware/docs/cv1-bootloader.md` and `cv1-manufacturing-and-field-recovery.md` (a stock MCUboot can erase an uploaded image; a wired reflash, no repair over Bluetooth), `omi/firmware/docs/gatt-map.md` "Installed bootloader identity" (characteristic 19B10043, 44 bytes, the checks a client makes), `omi/firmware/bootloader/cv1-bootloader-policy.json` (`approved_boot_sha256`), Omi's app `app/lib/utils/bootloader_fingerprint.dart` (the reading, bounded to 3 s, sent with its firmware lookup).
- Omi firmware release (MIT): `.github/workflows/firmware_release.yml`, `omi/firmware/scripts/ci/` (`build-cv1.sh`, `cv1_release.py`), `omi/firmware/omi/BUILD.md` (nRF Connect SDK v2.9.0); tags `Omi_CV1_v<version>`.
- Nordic nRF Connect Device Manager for Android (BSD-3-Clause): `FirmwareUpgradeManager` tasks, `ImageUploader`, `McuMgrBleTransport`; Zephyr's mcumgr as nRF Connect SDK v2.9.0 carries it (SMP over Bluetooth, image and OS groups, storage erase).
- Omi hardware: nRF5340, 512 MB on-board storage; offline recording 10–14 h per charge (omi.me).
- Omi at the tag `firmware/omi.pin` names (MIT), the agent's `omi` skill's sources: "How the Omi pendant works" (`docs/snippets/pendant-guide.jsx`: the light, quiet pauses, battery and storage estimates, how firmware reaches the pendant), the CV1 specs (`docs/doc/hardware/consumer/index.mdx`, `OmiConsumer.mdx`), the firmware (`main.c` light, `button.c`, `haptic.c`, `battery.c`, `battery_guard.h`, `transport.c`, `mic.c`, `capture_mute.c`, `rtc.c`, `safe_mode.c` and `Kconfig` recovery mode, `omi.conf`), Omi's app (device settings' Forget Device, double-tap action, diagnostics and charging help, its low-battery alert, its firmware update's battery rule and install check) and where Omi sends end users (`docs/doc/get_started/what-is-omi.mdx`: help.omi.me).
- Omi firmware v3.0.17: near-accurate timestamps for offline recordings.
- Omi docs, custom STT: with your own transcriber, Omi's app still forwards transcripts to Omi's backend.
- Claude Duet (claude.com/blog/claude-duet): one thread; morning brief; checks every few hours; approval before sending, paying, signing, deleting; cloud browser not yet viewable.
- Parakeet-TDT 0.6B int8 on sherpa-onnx, Pi-class board: 3.51% WER, 0.21 RTF.
- mautrix-gmessages docs: Google-account pairing via the browser session's cookies and an emoji confirmation; the phone must stay online. Google removed QR pairing (May 2026).
- Google: app passwords for IMAP with 2-Step Verification; secret iCal address.
- Tailscale pricing (Personal plan free, unlimited devices); tsnet (tailscale.com/docs/features/tsnet): a tailnet device embedded in a Go program, signed in by link or auth key, any control server.
- Android developer verification: sideloading unregistered apps moves to an advanced flow — four countries from 30 Sep 2026, globally in 2027.
