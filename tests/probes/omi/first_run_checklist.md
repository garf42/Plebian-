# First run with the real Omi

The build tests the Omi through a simulator. These checks prove the real device on the owner's phone. Each line is pass/fail; a failure goes to `build/gaps.md` with what was seen.

1. With Omi's own app holding no link to the pendant, open Omi → Pendants: Android asks for Nearby devices (Location on Android 11 and older), the Omi is listed, and its check pairs it; Android asks to leave Plebian out of battery optimization; the Omi page shows the live dot, its firmware revision and battery.
2. Talk for a minute with someone nearby. Today's ribbon fills while you talk; within a minute of the conversation ending its lines appear on the day page under two different speaker labels.
3. Talk with them again. Each voice now heard twice with no name (yours too) is a question in Tasks; answer each in your own words ("that's me", "that was …"). The next conversation carries the names.
4. Double-tap the Omi near the phone: one short buzz, and a tap on the ribbon at that minute.
5. Turn the phone's Bluetooth off, talk for a minute, double-tap (no tap; a long buzz only with Plebian's firmware), turn Bluetooth back on. Without opening the app, the Omi links again, and the minute syncs and lands at the time it was said.
6. Lock the phone and leave it for ten minutes while talking: the talk lands, and the Omi page shows the link held.
7. Walk out of Bluetooth range for a few minutes while talking, then come back: the Omi links again by itself and the stretch syncs at the time it was said.
8. Restart the phone with the Omi on and nearby, then open Plebian once: the Omi links without pairing again.
9. Walk out of Wi-Fi range with Tailscale on: send the agent a message; it answers.
10. Hold the Omi's button three seconds: it powers off, and the Omi page shows it out of range.
11. Reboot the box (`sudo reboot`). Once it is back, the app reaches it without pairing again (L0036).
12. With a release that carries the Omi firmware package and the Omi on its revision (Omi page: **Firmware** shows), battery at 30% or more: install it. The level fills, the Omi restarts and links again without pairing, and **Firmware** goes. Then turn the phone's Bluetooth off and double-tap: one long buzz; turn it back on and double-tap: one short buzz and a tap.
13. Ask the agent in Chat how much battery the Omi has, and what its light means right now: it answers with the level the Omi page shows, as of the app's last report, and the light from Omi's own firmware; it names its sources (Omi at the pinned tag, Plebian, the live state).
