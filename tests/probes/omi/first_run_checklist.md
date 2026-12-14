# First run with the real Omi

The build tests the Omi through a simulator (prefabs "Omi over BLE on the owner's phone" and universal_ble 3.3.0), and A27 lands its audio through the app's own tailnet node with no route from the OS to the box. These checks prove the real device on the owner's phone. Each line is pass/fail and carries an id.

- The owner never reads this file. The setup skill (`.claude/skills/setup/SKILL.md`) asks each item in conversation by its id and records the outcome on the box, in `first-run.jsonl` at the top of the owner's checkout (git-ignored).
- A `fail` reaches the build only as the owner sends it: the skill offers a new-issue link on the repository with the record filled in, which the owner opens signed in to GitHub. A `later` or a `fail` they keep stays on the box until a session in that checkout reads it.

1. `omi.pair` With Omi's own app holding no link to the pendant, open Omi → Pendants: Android asks for Nearby devices (Location on Android 11 and older), the Omi is listed, and its check pairs it; Android asks to leave Plebian out of battery optimization; the Omi page shows the live dot, its firmware revision and battery.
2. `omi.talk` Talk for a minute with someone nearby. Today's ribbon fills while you talk; within a minute of the conversation ending its lines appear on the day page under two different speaker labels.
3. `omi.voices` Talk with them again. Each voice now heard twice with no name (yours too) is a question in Tasks; answer each in your own words ("that's me", "that was …"). The next conversation carries the names.
4. `omi.tap` Double-tap the Omi near the phone: one short buzz, and a tap on the ribbon at that minute.
5. `omi.offline` Turn the phone's Bluetooth off, talk for a minute, double-tap (no tap; a long buzz only with Plebian's firmware), turn Bluetooth back on. Without opening the app, the Omi links again, and the minute syncs and lands at the time it was said.
6. `omi.locked` Lock the phone and leave it for ten minutes while talking: the talk lands, and the Omi page shows the link held (G061).
7. `omi.range` Walk out of Bluetooth range for a few minutes while talking, then come back: the Omi links again by itself and the stretch syncs at the time it was said (G061).
8. `omi.phone-restart` Restart the phone with the Omi on and nearby, then open Plebian once: the Omi links without pairing again (G060).
9. `omi.power` Hold the Omi's button three seconds: it powers off, and the Omi page shows it out of range.
10. `omi.box-reboot` Reboot the box (`sudo reboot`). Once it is back, the app reaches it without pairing again (L0036).
11. `omi.firmware` With a release that carries the Omi firmware package and the Omi on its revision (Omi page: **Firmware** shows), battery at 30% or more: install it. The level fills, the Omi restarts and links again without pairing, and **Firmware** goes. Then turn the phone's Bluetooth off and double-tap: one long buzz; turn it back on and double-tap: one short buzz and a tap.
12. `omi.ask` Ask the agent in Chat how much battery the Omi has, and what its light means right now: it answers with the level the Omi page shows, as of the app's last report, and the light from Omi's own firmware; it names its sources (Omi at the pinned tag, Plebian, the live state).
13. `omi.tailscale-off-home` With the Tailscale app off on the phone (or not installed) and the app joined by itself (Settings → Pair: **Tailnet** `joined`), at home on Wi-Fi: talk for a minute; the ribbon fills as you talk, the lines land on the day page, and a message in Chat is answered (G301).
14. `omi.tailscale-off-away` The same away from home on mobile data, the Tailscale app still off: the talk lands as it is heard, a message in Chat is answered, Journal opens the day page and a tap's stretch plays, Tasks and Omi open, and Settings → Pair reads Paired (G301).
