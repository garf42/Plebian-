# Plebian app — design conventions

## Intent
- The app is a watch face for an agent: very small but readable lettering, glass boxes lit by the real sun, and colour only where it carries meaning.
- This document is the contract for bringing the design into the existing build and for deriving anything the design hasn't modelled yet. When a new item is needed, build it from the rules below, not from general UI habits.
- Reference build: `reference/App.dc.html` in this bundle, an interactive 390 × 844 prototype that holds every value below. The live version is the Claude Design artifact "Plebian app screens", page "app": https://claude.ai/artifact/TxodZMrNn8yBrNGAn8NNRc
- In scope: visual system, component grammar, state meanings, motion, light.
- Out of scope: data model, backend, agent behaviour. You know the platform; build mechanics are yours.

## Bundle contents
- `plebian-design-conventions.md` — this document; the contract.
- `fonts/PlebianDialWide-Regular.ttf` — the app's only typeface. Ship it with `fonts/OFL.md` (licence) and `fonts/FONTLOG.md` (what was modified from the original).
- `reference/App.dc.html` — the prototype. It runs inside Claude Design's runtime, so it won't run on its own:
  - markup is an `x-dc` template with `{{ }}` value holes and `sc-for` / `sc-if` blocks
  - its font URL points at the design artifact's hosted copy
  - read it for exact values and structure
- `reference/app-logic.js` — the prototype's engine, extracted from the same file for reading. It holds the cushion outline, the colour sweep and consume, the body physics (wind, curl, ice, collisions), the solar position, the lighting and the shadow shader.
- `assets/manicule.svg` — the nav hand, white fill, as drawn in the pill.
- `assets/icons/*.svg` — every icon the app uses, at the app's grid and stroke. Names match the meanings in "Component grammar".

## Standing rules (apply to everything)
- **Two or more functions per part.** Every part does at least two jobs, and its look follows from those jobs. A requested feature should fall out of existing structure, not arrive as a bolted-on block. Examples:
  - the Claude card's URL row is also its copy row
  - the count badge both counts and calls attention
  - the tap marks on a day row are also its tap count
- **No explanatory text.** No hints, captions, instructions or empty-state sentences. Empty means absent: a zero count shows nothing. If a section needs explaining, the layout is wrong.
- **No arbitrary numbers.** Every size, gap and duration comes from the grid, the font or the motion unit. If a value can't be derived, it becomes a setting the owner tunes; never a hand-picked constant.
- **No canned replies or command words.** Discussing anything opens chat with the item quoted. The owner answers in their own words.
- **Structure over good behaviour.** Prefer designs that are right by construction. Example: text is centred by trimming the line box and using equal padding, not by nudging offsets.
- **One typeface, regular weight only.** No bold, no italic, no browser-synthesised styles.
- **Settled stays settled.** Anything in this document is a decision. If a rule doesn't settle a case, flag it to the owner rather than guess.

## Grid and measures (px)
- Reference canvas: 390 × 844. Ground colour: `#ECECEC`.
- **Rim = 6.** It is the inner padding of every bubble and the distance from a bubble's edge to the circle inside it.
- **Circle = 36** for action buttons; the back button is 40.
- **Control row = 36 + 2 × 6 = 48.** This is the height of fields, toggles, the composer and the archive door.
- **Text inset:**
  - bubbles: 18 from the bubble edge (6 rim + 12)
  - squares: 11 horizontal, 8 vertical
- **Page padding:**
  - top 68 = 14 margin + 40 nav + 14
  - sides 14
  - bottom 32
  - chat's bottom clears the composer: 48 + 2 × 14 = 76
- **Gap between stacked boxes** is set by the density setting, interpolating from 16 down to 6 (the rim). Line height interpolates from 1.55 down to 1.30 (the font's natural height). At the current density of 100%, that gives gap 6 and line height 1.30.
- **Message widths:** Plebian's messages are at most 86% wide, left-aligned; yours are at most 80%, right-aligned.
- **Room for circles inside a text box:** text reserves n × 36 + (n − 1) × 6 on the right, so circles can appear without reflowing the text.
- **Marks:** 6 × 6.
- **Count badge:**
  - 13 high, with equal side padding of (13 px − one figure's width) / 2, where a figure is 0.8203 em wide
  - one digit therefore makes a square
  - the figure is centred by trimming it to its cap height (see Type), so there is no spare width to misplace

## Type
- **Font: Plebian Dial Wide** (`fonts/PlebianDialWide-Regular.ttf`). Fallback: `ui-monospace, monospace`.
- **What it is:** Routed Gothic Wide by Darren Embry (OFL 1.1), renamed because "Routed Gothic" is a Reserved Font Name, with vertical metrics changed so capitals sit exactly centred in the line box on every platform. Units per em 1024, cap height 736.
- **How it was made** (for the record; the file is in the bundle), starting from `routed-gothic-wide.ttf`:
  - OS/2: typo ascender 880, typo descender −144, typo line gap 0
  - hhea: ascent 880, descent −144, line gap 0
  - turn on the USE_TYPO_METRICS flag in OS/2 fsSelection
  - name IDs 1, 4 and 16 → "Plebian Dial Wide"; name ID 6 → "PlebianDialWide-Regular"
  - keep the copyright and licence entries
  - Why these numbers: ascent − descent = cap height, and the total span stays 1024.
- **Styles** (letter-spacing is "ls"):

| Role | Size | Line height | ls | Case | Used for |
|---|---|---|---|---|---|
| TEXT | 13 | density (1.30–1.55) | 0 | as written | all content, whoever said it |
| LAB | 9 | 1.2 | 1.1 | uppercase | labels, tags, status words, keys, metadata, nav labels |
| TITLE | 12 | 1.2 | 2 | uppercase text | page-header names |
| STAMP | 7 | 1.2 | 1.1 | uppercase | times, dates, sources; the smallest text on any page |
| Wordmark | 13 | 1 | 0 | lowercase | "plebian" in the nav |

- **Uppercase by construction:** labels and stamps use text-transform. Never type text in capitals.
- **Stamp format:** 24-hour time first, then the date: `07:02 · SUN NOV 15`. Where the day is already known from context, use time alone or `HH:MM · DOW`.
- **Single-line labels in fixed-height controls:** trim the line box to the cap height (`text-box: trim-both cap alphabetic`) and centre the label with flex. The corrected font metrics cover browsers that lack text-box.
- **Text colour:**
  - on boxes: black, with `rgba(0,0,0,.5)` for keys, secondary values and placeholders
  - on slabs (the dark controls): white, with `rgba(255,255,255,.62)` for inactive nav labels

## Colour carries meaning
- Every colour stands for a source or a status. Never add colour for decoration.

| Name | Hex | Meaning | Where it appears now |
|---|---|---|---|
| Clear | `#F5F5F5` | Plebian's words; neutral records and headers | agent messages, day rows, page headers, archive door |
| Orange crystal | `#FFCFB8` | your past words | sent messages, your notes, your search results |
| Blue | `#CCE3F1` | heard: what the Omi heard others say | heard lines in taps; heard search results |
| Green | `#CCF4DD` | stands: approved, kept, or an open container | approved items, kept rules, tap bubbles, settings sections, DAYS/TAPS toggle |
| Yellow | `#FEFFC8` | pending: waiting on you | questions, drafts, pending proposals, claims to answer |
| Red | `#FFC0B4` | rejected | denied proposals, turned-down drafts |
| Vivid | `#FF6600` | only what you are operating right now | composer, text fields, open-tasks dot, count badge, tap marks |
| Slab | `#49637C` | controls you operate | nav pill, action circles, back button |
| Live | `#00E05A` | a device is connected | the Omi dot |
| Ink | `#000000` | graphics | hatched bars |

- **Quotes keep their source's colour** wherever they appear: in the composer, in a sent message, or inside another box.
- **A new box colour** takes a new hue at green's tint strength: mix white toward that hue's most saturated in-gamut sRGB colour by the same proportion green uses. It then belongs to the same family, and its shadow tint is derived automatically (see Light).
- **Slab lighting:** slabs carry a fixed 125° gradient multiplied by the scene's light. Stops: `#848DB3` at 0%, `#5D739B` at 30%, `#49637C` at 55%, `#3B555A` at 78%, `#2D4839` at 100%.
- Never use dark or black content boxes. Dark is reserved for slabs.

## Shapes
- **Square** — radius 6, side bulge 1.5. For settled records: things already said or done.
- **Bubble** — radius 16, side bulge 2.5. For anything still open to action: containers, pending items, fields, doors.
- **Circle** — a true circle. Used for single actions (36 slab with icon) and the back button (40). Circles never bulge.
- **Cushion outline** (applies to every square and bubble, nested boxes included):
  - the outline fills its box; each side is a circular arc that touches the box at its midpoint and dips in by the bulge (the arc's sagitta) at its ends
  - side-arc radius R = (L²/4 + s²) / (2s), where L is the side length and s the bulge
  - corners are circles of radius r tangent to both adjacent arcs; each corner's centre is where circles of radius R − r, drawn around the two neighbouring arc centres, intersect
  - radii between 6 and 16 interpolate the bulge linearly between (6, 1.5) and (16, 2.5); below 6 the bulge is r × 1.5 / 6
  - shadows use an equivalent plain corner radius, req = (distance from the box corner to the corner circle's centre − r) / (√2 − 1), so the shadow's corners match the outline
- **Nesting:** a box inside a bubble sits inside the 6 rim and is itself a bubble (proposal panels, quote box, fields).
- **When an item settles,** its corners morph from bubble to square during the colour sweep (see Motion).

## Component grammar
- **Message:** a square in its source colour. TEXT, then a STAMP line 2 below. Plebian's are left-aligned; yours are right-aligned.
  - a message you sent through Claude is yours: orange, right-aligned; its STAMP line names its source at its end, `07:02 · CLAUDE` on the day page, after the date in the thread (`07:02 · SUN NOV 15 · CLAUDE`); the agent's answers to it carry no source
- **Quote:** an inner box in the source's colour. A LAB "who" with a STAMP "when" beside it, then TEXT (clamped to 2 lines in the composer).
- **Status item** (task, proposal, draft, claim):
  - a box in its status colour: a bubble while open, a square once settled
  - top row: LAB tag on the left, LAB status or STAMP time on the right
  - then TEXT, then LAB metadata
  - circles on the right for its actions
- **The stamp row doubles as the action row:** when a card has a source, time or URL, put it on the left and the circles on the right of the same 36 row (the Claude card's URL). A URL is TEXT as written, never a STAMP: its path keeps its case.
- **Grow bubble** (settings section, tap):
  - green bubble with a 36 header row inside the rim: LAB title (trimmed), any badge, then a chevron circle that rotates 180° when open
  - its contents expand in place, with gaps of 6
- **Door:** a clear bubble, 48 high, with a LAB title on the left and a LAB count on the right. It opens a pushed page. Use a door when what's behind it is a collection that keeps growing (the archive).
- **Row that opens a page:** a clear square with LAB name and STAMP date (plus tap marks) on one line, then a TEXT line (day rows).
- **Page header:** a clear square with the TITLE on the left and a LAB or STAMP on the right (count, date, live state), optionally followed by a key/value grid.
- **Key/value grid:** two columns. Keys are LAB at 50% black; values are LAB. Column gap 14, row gap 5, inset 12 inside a bubble.
- **Field:**
  - a vivid bubble, 48 high, with a TEXT input and a lowercase placeholder at 50% black
  - the field's own action sits at its trailing end as a circle (send, save, scan, connect, pair)
  - labels are for screen readers only
  - an input starts at zero width and fills whatever room its row leaves; a field beside other controls shrinks to fit, so no field can push past the page edge whatever the font's width
- **Toggle:** a green bubble, 48 high, showing the current state as LAB with a swap circle (DAYS/TAPS).
- **Nav pill:**
  - a slab at the top left (14, 14), 40 high, cushion radius 16
  - collapsed: the wordmark plus the manicule, pointing right
  - open: CHAT · JOURNAL · TASKS · OMI · gear, spaced evenly across the available width; the manicule mirrors
  - active label white, others at 62%
  - status dots sit to the right of their label: vivid = open tasks, live green = Omi connected
- **Back:** a 40 slab circle at the top right, shown only on pushed pages. It slides in and out.
- **Composer:** a vivid float, 14 in from the bottom edge, 48 high. It grows to hold a quote.
- **Marks and dots:**
  - 6 × 6 vivid squares mark recorded moments (taps)
  - 6 px round dots show live states
- **Graphics:** black hatched bars only, 2 px ink with 1 px gaps — vertical for waveforms, horizontal for levels such as battery. No charts in other styles.
- **Icons:**
  - drawn on a 24 grid with stroke 1.8, square caps and mitred joins; 18 px inside circles; the gear is 15 px with stroke 1.6
  - each icon has a meaning; reuse it rather than adding a near-duplicate:
    - reply = discuss, or answer in chat
    - x = deny, remove, drop
    - check = approve, save, connect, pair, place, copy
    - send = up arrow
    - back
    - find
    - play and pause
    - open = ↗ external
    - chevron = expand
    - swap
    - cycle = change a model
    - scan
    - gear = settings
  - a new icon follows the same grid and stroke

## Interaction rules
- **More than one decision:** the item's circles appear only once you select it. They pop in from the right edge (scale and fade). Nothing moves, because the text already reserved their room.
- **Decision order, left to right:** discuss, deny, approve.
- **Discuss or answer anything:** this opens chat with the item quoted in its own colour.
- **In place or a new page:**
  - expand in place for a fixed set of details or fields
  - push a page for a collection that keeps growing, or for an item's full view (day, archive)
  - pushed pages show back; top-level pages are reached through the nav
- **Settled items that would pile up** are consumed into a record: the decided panel sweeps to its new colour, slides down into the door and is absorbed. The door's count goes up.
- **Search results:** square rows coloured by source.
- **Accessibility:**
  - every circle's label names its action and its object (for example "Approve: …")
  - grow bubbles and selectable items carry expanded state
  - the nav marks the current page
  - every input has a screen-reader label

## Motion
- **Motion unit T** is the transition setting: 0.45 s. Durations scale from T. Travel time is T × √(distance / viewport width).
- **Boxes are physical bodies.** Mass comes from area; they collide as rotated boxes and have friction. Nothing passes through anything.
- **Changing pages through the nav:**
  - pages are ranked: chat < days < taps < day < tasks < omi < settings < archive; going up the ranking moves content leftward
  - outgoing boxes are blown off-screen by a gusting wind in the direction of travel
  - incoming boxes slide in from the far side like curling stones: a curved path (sideways offset = the curl setting, 120) with a little spin, settling exactly in place
  - a box that exists on both pages (same identity) doesn't leave; it glides to its new position
- **New item:** it launches from where it was made (a sent message leaves the composer) and glides into place. Neighbours reflow on the same timing.
- **Grow:** the bubble's height animates; everything below reflows with it.
- **Status change:** the new colour sweeps left to right over the old one across T, eased in and out, while the corners morph.
- **Consume:** the panel moves down to the door and fades, while the rows below rise by exactly its height and the container shrinks with them, so the gap stays constant.
- **Small UI motion:** chevron rotation, nav pill width and the back button's slide take 0.35 s ease. Pop-in circles take 0.25 s to scale and 0.2 s to fade.

## Light and material
- **Every content box is a glass tower** standing on the ground, 76 high (the tower-height setting).
- **The sun** is placed at its real position for the hour and latitude (or the live clock), at a distance of 850 from the screen's centre. The light source is 50 across (the lamp-size setting).
- **Shadows:**
  - towers cast coloured shadows, drawn pixelated at 2 px
  - each glass colour's tint comes from light absorption through the glass
  - every glass is tuned so its shadow tint has the same OKLab lightness and chroma (the mean of the blue and green glass); only the hue differs, so no colour casts a louder shadow than another
  - shadow colour strength is 40%; glass opacity is 0
- **Box faces** are lit by light coming through the glass walls (Fresnel), drawn as gradient layers. Nested boxes are lit too, and neighbouring towers block light.
- **Day and night:** daylight, twilight and moonlight are all modelled. In low light, the ink colour shifts the way human eyes shift colour in the dark.
- **Every content box declares its kind** (clear, orange, blue, green, yellow, red) so it is lit and casts a shadow. A new colour's absorption is derived the same way. The vivid composer is lit but casts no tower shadow.
- **Tuned values to carry over:**
  - live clock off; hour 5.25; day-cycle on; latitude 1
  - tower height 76; sun distance 850; lamp size 50
  - glass opacity 0; shadow colour 40%; shadow pixel 2
  - transition 0.45; curl 120; density 100%

## Voice
- **Plebian writes** short, concrete, sentence-case lines, with the fact and where it came from: "Dale said it at 2:09pm today."
- **Your words** stay exactly as typed; lowercase is fine.
- **Status words:** PENDING, APPROVED, DENIED, PLACED, DROPPED, QUESTION, DRAFT, KEPT.
- **Tags:** BREAKAGE, SECURITY, IDEA.
- **Separators:** " · " (middle dot), as in `REPLAY · 3 PAGES CHANGE`.
- **Figures:** exact amounts in $ with cents where known; counts as "14 of 14".

## Deriving an item that isn't modelled
1. **Whose is it, or what state is it in?** That sets its colour (see the colour table).
2. **Settled or still open?** Settled → square. Open → bubble.
3. **What can be done to it?** Circles, with icons chosen by meaning. Reserve their room. If it has more than one decision, the circles pop in on select.
4. **Fixed details or a growing collection?** Fixed → grow in place. Growing → a door and a pushed page.
5. **Which text plays which role?** Content is TEXT; labels and status are LAB; time and source are STAMP; page names are TITLE.
6. **Size it from the grid:** 36 / 48 / rim 6 / insets 18 and 11. Gaps come from density.
7. **State changes** use the sweep and corner morph. Settled items that would pile up are consumed into a record.
8. **Make it a tower** of the right kind so it is lit and casts a shadow. Nested boxes get the cushion outline too.
9. **Check before shipping:**
   - it does at least two jobs
   - there is no explanatory text
   - there are no hand-picked numbers
   - vivid orange appears only where you are operating something right now
   - colour carries a meaning
- **Worked example — a reminder Plebian set for you:**
  - yellow bubble in Tasks
  - LAB `REMINDER` with STAMP time on the top row; TEXT body
  - circles: discuss, x (dismiss), check (done)
  - done → it sweeps to green and becomes a square
- **Worked example — a new connected account:**
  - a key/value row in the FEEDS section: `TEXTS` / `CONNECTED` with a STAMP
  - not connected → the value reads `NOT CONNECTED`
  - no extra box and no helper text
- **Worked example — the Claude card** (Settings):
  - a grow bubble titled `CLAUDE`, with a key/value grid inside
  - `STATUS` / the door card's status, one of: `CONNECTED`, `NOT CONNECTED`, `HTTPS OFF` (the library's `HTTPS must be enabled`), `NO FUNNEL` (`"funnel" node attribute not set`, and a Headscale tailnet), `PORT REFUSED` (`port … is not allowed for funnel`), `FUNNEL REFUSED` (any other refusal), `CERTIFICATE FAILED` (a renewal that failed), `NO TAILNET` (the box's tailnet off or not joined); no library text is shown
  - not connected → a check circle connects (signed with the device key)
  - connected → the URL row: TEXT URL as written (its path is case-sensitive), copy circle on the right; it stays while the door is open
  - just connected, and only then → the token row: TEXT as written (its case carries meaning), copy circle on the right; it is not shown again
  - connected → an x circle revokes (signed with the device key)
  - circle labels: `Connect: Claude`, `Copy: URL`, `Copy: token`, `Revoke: Claude`
- **Worked example — the tailnet** (the first-run Pair page and Settings → Pair):
  - a key/value row: `TAILNET` / the node's status, one of: `KEY EXPIRED` (the key's expiry has passed, whatever the state), `JOINED` (running), `JOINING` (starting, or waiting on the tailnet admin's approval), `NOT JOINED` (anything else: needs sign-in, stopped, never started)
  - not joined or key expired → a field for the control server, placeholder `control` (empty joins Tailscale's), and a check circle that joins (opens the node's sign-in link); label `Join: tailnet`
  - each key with an expiry → a row `BOX KEY EXPIRES` or `PHONE KEY EXPIRES` / its date as STAMP; no expiry → no row
- Every string in these two cards, statuses included, is at most four words.

## Done means
- Every screen already built follows these conventions: tokens, shapes, colour meanings, type roles, motion and light.
- Grid, type, colour and motion are defined once and everything reads from them, so new items are derived, not hard-coded.
- The font ships as Plebian Dial Wide from `fonts/`, with `OFL.md` and `FONTLOG.md` alongside it.
- Anything these rules don't settle is listed for the owner rather than guessed.
