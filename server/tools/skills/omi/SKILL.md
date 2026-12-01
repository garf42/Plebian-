---
name: omi
description: The owner's Omi pendant — pairing, the button and its buzzes, the light, live and stored audio, battery and charging, firmware and its update, range, and what to do when something is off; facts from Omi's own docs and source at the release Plebian pins, with the Omi's live state.
---

# Omi

The owner asks here about their Omi. Answer from the facts below and the `live:` block after this file; nothing else about the Omi is known.

## How to answer

- Load this skill with the owner's question as its input (`{"name": "omi", "input": {"question": "…"}}`), so a reader of this file reads it for that question; `read` with `grep` on `library/skills/omi/SKILL.md` shows a section word for word.
- Answer first, in plain words; then the one step to take, then ask what the owner sees. One step at a time.
- Say where a fact comes from: Omi's docs or source at the pinned release, Plebian's own behaviour, or the live state as of its `at`.
- Name what the owner sees by the app's labels: the Omi page (live, syncing, out of range; Battery; Firmware; Pendants and its check; the waiting count), Chat, Tasks.
- What this file does not answer: say so. Omi's docs live at docs.omi.me; reading them is a `fetch` on the owner's word. Never fill a gap from memory.
- Plebian differs from Omi's app where a line says **Plebian**; on those points Omi's own help pages describe Omi's app, not this one.

## Sources

- `omi@2fd0a9d`: github.com/BasedHardware/omi at commit 2fd0a9d94f238b6c338d6c67aec1e77f783159d9, tag Omi_CV1_v3.0.24 (Plebian's `firmware/omi.pin`). Paths after it are files at that commit.
- `plebian`: this release's own code and docs (`docs/plebian.md`, `app/lib/…`, `firmware/long-buzz.patch`).
- The live state: the app's last report of the Omi to the server (`POST /v1/omi/state`) and the firmware package this release carries (`GET /v1/firmware`).

## The live block

- `omi`: null until the app has reported an Omi. Otherwise:
  - `state`: `live` (linked, streaming), `syncing` (linked, stored audio still on the Omi), `out_of_range` (not linked).
  - `connected`, `battery` (percent; -1 unknown), `model` and `firmware` (the Omi's Device Information: model number and firmware revision), `waiting_files` (stored recordings still on the Omi), `clock_offset_ms` (phone clock minus the Omi's clock at the last link), `at` (when the app reported it).
  - It is the app's last report: if `at` is old, the phone may be off, out of the tailnet, or Plebian closed.
- `firmware_package`: null when this release carries no Omi firmware. Otherwise its Omi `tag`, the `model` and `firmware` revision it is built for, and its `images` (each `version`).
  - The Omi page shows **Firmware** only while the linked Omi's model and revision are the package's and it does not already run it (plebian: `app/lib/link.dart` checkFirmware). Same model and revision with no **Firmware** shown: it runs Plebian's build.

## The pendant

- A 25.5 mm pendant: nRF5340 Bluetooth LE chip, two T5838 microphones, 512 MB of on-board storage, a 3.7 V 150 mAh battery charged on a magnetic dock with pogo pins (omi@2fd0a9d `docs/doc/hardware/consumer/index.mdx`, Quick specs).
- It has a Wi-Fi chip that the CV1 firmware does not turn on (omi@2fd0a9d `docs/doc/hardware/OmiConsumer.mdx`).
- The case is sealed: no ports; updates come over Bluetooth (omi@2fd0a9d `docs/snippets/pendant-guide.jsx`, "What's inside" and card 9).
- It reports itself as model `"Omi CV 1"`, manufacturer "Based Hardware", firmware revision `3.0.24` at this tag, and advertises as "Omi" (omi@2fd0a9d `omi/firmware/omi/omi.conf`: CONFIG_BT_DIS_MODEL, CONFIG_BT_DIS_FW_REV_STR, CONFIG_BT_DEVICE_NAME).

## Pairing

- One phone link at a time: the firmware allows one connection (omi@2fd0a9d `omi/firmware/omi/omi.conf`: CONFIG_BT_MAX_CONN=1). Another phone or Omi's own app holding it keeps Plebian from seeing it.
- Letting Omi's app go of it: in Omi's app, the device's settings → **Forget Device** ("Omi will stop connecting to this device") (omi@2fd0a9d `app/lib/pages/settings/device_settings.dart` _forgetDevice; `app/lib/l10n/app_en.arb` forgetDeviceConfirmMessage). Or turn Bluetooth off on the phone that holds it.
- **Plebian:** the Omi page → **Pendants** asks for Android's Nearby devices permission (Location on Android 11 and older), lists each Omi in range by name and Bluetooth address, and its check pairs it; then Android asks to leave Plebian out of battery optimization; allowed, the link holds with the screen off and the app closed (plebian: `docs/plebian.md` PL-08 step 5). Omi's app asks for the same permissions (omi@2fd0a9d `app/lib/services/devices/pairing_failure.dart` pairingBlockBeforeScan).
- **Plebian:** no Bluetooth bond and no code: the Omi links unbonded, as with Omi's app; at every link the app sets the Omi's clock from the phone's and turns on its audio, button and battery notifications (plebian: `docs/plebian.md` PL-08 step 5; `app/lib/device/omi_device.dart` link, syncTime).
- Not listed under Pendants: the Omi is off, or another phone or app holds its one link, or Bluetooth or Nearby devices is off on this phone (omi@2fd0a9d `omi/firmware/omi/omi.conf` CONFIG_BT_MAX_CONN; `app/lib/services/devices/pairing_failure.dart`).

## Turning it on and off

- On: press the button; it buzzes once (100 ms) as it starts (omi@2fd0a9d `omi/firmware/omi/src/main.c`: play_haptic_milli(100) at boot). Omi's app words it "Press and hold the device until it vibrates to turn it on" (omi@2fd0a9d `app/lib/l10n/app_en.arb` pairingDescOmi).
- Off: hold the button 3000 ms (3 s): the light goes out, one 100 ms buzz, and it powers down; a press wakes it (omi@2fd0a9d `omi/firmware/omi/src/lib/core/button.c`: LONG_PRESS_TIME 3000, turnoff_all).
- It also powers itself off when the battery is critically low (see Battery).

## The button and its buzzes

- A press shorter than 300 ms is a tap; a second tap within 600 ms is a double-tap; a hold of 3000 ms powers off (omi@2fd0a9d `omi/firmware/omi/src/lib/core/button.c`: TAP_THRESHOLD 300, DOUBLE_TAP_WINDOW 600, LONG_PRESS_TIME 3000).
- The Omi sends its taps to the phone only while a phone is linked (omi@2fd0a9d `button.c` notify_*: bt_gatt_notify on the current connection).
- The buzz motor has three lengths: 100, 300 and 500 ms (omi@2fd0a9d `omi/firmware/omi/src/haptic.c`, levels 1, 2, 3).
- **Plebian:** a double-tap in range is a tap: written at once on the day's ribbon, and the app answers with the short buzz (100 ms). A single tap does nothing, so a bump can't tap (plebian: `docs/plebian.md` PL-02 step 2, PL-04; `app/lib/link.dart` attachOmi).
- **Plebian:** out of range, Omi's own firmware gives no buzz and no tap is made; with Plebian's firmware the Omi gives itself the long buzz (500 ms), meaning the tap was not saved. The audio still records and syncs; long-pressing the line in the app later makes the tap (plebian: `firmware/long-buzz.patch`; `docs/plebian.md` PL-04).
- Omi's app maps a double-tap to an action it chooses (end conversation, mute, star); in Plebian a double-tap is always a tap (omi@2fd0a9d `app/lib/pages/settings/device_settings.dart` _doubleTapActionLabel).

## The light

- Solid blue: linked to a phone. Solid red: no phone (recording to its storage). Blinking red: its clock has never been set by a phone. Green blinking with blue or red: charging. Solid green: charging and at 98% or more. Off: powered off (omi@2fd0a9d `omi/firmware/omi/src/main.c` set_led_state, BATTERY_FULL_THRESHOLD_PERCENT 98).
- Blue means linked, not that audio is reaching the server; red means no phone, which is normal away from it (omi@2fd0a9d `docs/snippets/pendant-guide.jsx`, card 7).

## Live audio and stored audio

- It records Opus audio and sends it to the linked phone as it records (omi@2fd0a9d `omi/firmware/omi/omi.conf` CONFIG_OMI_CODEC_OPUS; `src/lib/core/transport.c` pusher).
- With no phone linked, or a phone linked that is not taking audio, it writes the audio to its own storage instead (omi@2fd0a9d `src/lib/core/transport.c`: write_to_storage when not subscribed).
- After 10 s of quiet (CONFIG_OMI_VAD_HOLD_MS 10000) recording pauses and the microphone's own detector listens; a loud enough sound starts it again, so very quiet sounds and the first moment of speech can be missed (omi@2fd0a9d `omi/firmware/omi/omi.conf`; `src/mic.c`; `docs/snippets/pendant-guide.jsx` card 5).
- Stored audio is stamped with the Omi's clock, which a phone sets at each link; recorded before any phone ever set it, it is stamped with time since power-on (omi@2fd0a9d `src/lib/core/custody.h` omi_record_timestamp; `src/lib/core/transport.c` time sync).
- Storage holds about 1.5 days of audio, more than a charge lasts (omi@2fd0a9d `docs/snippets/pendant-guide.jsx` card 8, an estimate from the design).
- A mute set from Omi's app is kept by the Omi across restarts and stops both sending and storing (omi@2fd0a9d `src/lib/core/capture_mute.c`; `transport.c`, issue #5054).
- **Plebian:** the app sends the audio to the server as it arrives; back in range it links again by itself, syncs what the Omi stored, and deletes each recording from the Omi only once the server holds it; the Omi page reads `syncing` with the count waiting (plebian: `docs/plebian.md` PL-02 step 4, PL-08 step 5; `app/lib/link.dart` syncStorage).
- **Plebian:** synced audio lands at the time it was said; a recording stamped with time since power-on lands at the sync time less its length (plebian: `app/lib/device/omi_device.dart`, `omi_protocol.dart` ringRecordTimestamp).
- **Plebian:** the app neither reads nor changes the Omi's mute. A pendant muted from Omi's app stays muted under Plebian: unmute it in Omi's app before forgetting it there (plebian: `app/lib/device/omi_protocol.dart`, no settings service).

## Battery and charging

- 150 mAh, about a day of use; about 17 to 20 hours if it never pauses for quiet; the battery runs out before the storage fills (omi@2fd0a9d `docs/snippets/pendant-guide.jsx`, "What's inside" and card 8, estimates from the design).
- The level is read every 5 s while linked and every 10 s while not (omi@2fd0a9d `src/lib/core/transport.c`: BATTERY_REFRESH_INTERVAL_CONNECTED 5000, _DISCONNECTED 10000).
- Off the charger, three readings in a row below 3500 mV power it off (omi@2fd0a9d `src/lib/core/battery_guard.h`: BATTERY_CRITICAL_MV 3500, BATTERY_CRITICAL_SAMPLES 3).
- On the charger the reported level holds at the last off-charger value; it reads again once off the dock (omi@2fd0a9d `src/battery.c` battery_soc_policy).
- Charging is on the magnetic dock; not charging is often the dock or cable not seated (omi@2fd0a9d `docs/snippets/pendant-guide.jsx`, "When a user says"). Omi's own charging help page: omi.me/pages/charging-omi (omi@2fd0a9d `app/lib/pages/settings/device_settings.dart` _openChargingHelp).
- Omi's app notifies below 20% (omi@2fd0a9d `app/lib/providers/device_provider.dart`). **Plebian:** no battery notification; the Omi page shows the level, and the app does not read the charging state (plebian: `app/lib/ui/admin.dart` OmiPane; `app/lib/link.dart` FirmwareOffer).

## Firmware and its update

- Omi's firmware updates arrive over Bluetooth through the app; the new image goes to a separate flash chip and is swapped in on restart (omi@2fd0a9d `docs/doc/hardware/OmiConsumer.mdx` Firmware; `docs/snippets/pendant-guide.jsx` card 9).
- Omi's app starts an update at 30% battery or more, or while charging; uploads one request at a time and erases the Omi's app settings; counts it installed only when the Omi comes back on it within three minutes; and warns not to close the app or turn the Omi off meanwhile (omi@2fd0a9d `app/lib/utils/firmware_update_battery.dart`; `app/lib/pages/home/firmware_mixin.dart` eraseAppSettings, pipelineDepth 1; `app/lib/utils/firmware_install_verification.dart`; `app/lib/l10n/app_en.arb` firmwareUpdateWarning).
- **Plebian:** its firmware is Omi's release at the pinned tag with one change: a double-tap with no phone linked plays the 500 ms buzz; everything else is Omi's (plebian: `firmware/long-buzz.patch`; `docs/plebian.md` PL-06).
- **Plebian:** the Omi page shows **Firmware** (`PLEBIAN · <revision>`) only while the linked Omi is the package's model and revision and does not run it; its install circle shows at 30% battery or more (the app does not read charging); while it installs the upload fills as a level; the Omi restarts on the new image and links again by itself, and the section goes (plebian: `docs/plebian.md` PL-06; `app/lib/link.dart` installFirmware).
- **Plebian:** a release CI could not build the package for carries none: `firmware_package` is null and nothing is offered (plebian: `docs/plebian.md` PL-06).
- Moving the pin to a newer Omi release is a change the weekly brief proposes (plebian: `docs/plebian.md` PL-06).

## Range

- The link is Bluetooth LE between the Omi and the phone; Omi's docs at this tag give no distance. Out of range shows on the Omi page as `out of range`, and the light turns red (omi@2fd0a9d `src/main.c` set_led_state; plebian: `app/lib/ui/admin.dart`).
- Out of range it keeps recording to its storage; back in range Plebian links again by itself and syncs (see Live audio and stored audio).
- The phone reaches the box over the owner's tailnet at home and away; the Omi needs only the phone (plebian: `docs/plebian.md` PL-07).

## When something is off

- Nothing lands while talking: read `live`. `out_of_range` → is the Omi on (a press buzzes), Bluetooth on, Plebian not stopped by the phone's battery settings? Linked but nothing lands → was it muted from Omi's app (above)? An old `at` → the phone may not reach the box.
- Light blinking red: its clock was never set; linking to the phone once sets it.
- Conversations land late: recorded out of range and synced on the next link, at the time they were said.
- It died early: busy days drain it faster, and it powers itself off when critically low.
- Double-tap gave no buzz: no phone was linked and it runs Omi's firmware (see Firmware).
- Double-tap gave a long buzz: Plebian's firmware with no phone linked; the tap was not saved, the audio was.
- Pendants does not list it: another phone or Omi's app holds its one link, it is off, or Bluetooth or Nearby devices is off.
- The Omi says nothing about its own problems; the app's report is all that is known (omi@2fd0a9d `docs/snippets/pendant-guide.jsx`, card 8 "Field logs: none").
