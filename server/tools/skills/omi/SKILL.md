---
name: omi
description: The owner's Omi pendant — pairing, the button and its buzzes, the light, live and stored audio, battery and charging, firmware and its update, recovery mode, range, and what to do when something is off; facts from Omi's own docs and source at the release Plebian pins, with the Omi's live state.
---

# Omi

The owner asks here about their Omi. Answer from the facts below and the `live:` block after this file; nothing else about the Omi is known.

## How to answer

- `use` loads this skill with the owner's question as its input (`{"name": "omi", "input": {"question": "…"}}`). A reading this long goes to a reader whose task is the call with that question, and its notes come back (TP-02 step 11; plebian: `server/loop/sub.go` readOutput). `read` with `grep` on `library/skills/omi/SKILL.md` gives a section word for word.
- Answer first, in plain words; then the one step to take, then ask what the owner sees. One step at a time.
- Say where a fact comes from: Omi's docs or source at the pinned release, Plebian's own behaviour, or the live state as of its `at`.
- Name what the owner sees by the app's labels: the Omi page (live, syncing, out of range, each with charging while it charges; Battery; Firmware; Pendants and its check; the waiting count), Chat, Tasks.
- What this file does not answer: say so; never fill a gap from memory. Omi sends end users to its help center, help.omi.me (device setup, charging, pairing); docs.omi.me is for builders (omi@23c002f `docs/doc/get_started/what-is-omi.mdx`). The agent reads neither: the owner's exchanges have no web reads.
- Plebian differs from Omi's app where a line says **Plebian**; on those points Omi's own help pages describe Omi's app, not this one.

## Sources

- `omi@23c002f`: github.com/BasedHardware/omi at commit 23c002fef0b5513b5d29e345dcf91c7c4102ee91, tag Omi_CV1_v3.0.26 (plebian: `firmware/omi.pin`). Each path after it is a file at that commit, from the repository's root.
- `plebian`: this release's own code and docs (`docs/plebian.md`, `app/lib/…`, `firmware/long-buzz.patch`).
- The live state: the app's last report of the Omi to the server (`POST /v1/omi/state`) and the firmware package this release carries (`GET /v1/firmware`).

## The live block

- `omi`: null until the app has reported an Omi. Otherwise:
  - `state`: `live` (linked, streaming), `syncing` (linked, stored audio still on the Omi), `out_of_range` (not linked).
  - `connected`, `battery` (percent; -1 unknown), `charging` (true on the dock charging, false off it; null unknown: a firmware without the charging status, or not linked), `model` and `firmware` (the Omi's Device Information: model number and firmware revision), `waiting_files` (stored recordings still on the Omi), `clock_offset_ms` (phone clock minus the Omi's clock at the last link), `at` (when the app reported it).
  - When `at` is: the app reports at each link, at each battery level the linked Omi sends, at each change in charging, and as a sync goes; at a loss it reports `out_of_range` once and nothing until the next link (plebian: `app/lib/link.dart` postOmiState). A report that changes nothing moves only `at` (plebian: `server/audio/audio.go` OmiState). A linked Omi sends its level every 5 s (omi@23c002f `omi/firmware/omi/src/lib/core/transport.c` BATTERY_REFRESH_INTERVAL_CONNECTED 5000; Zephyr's bt_bas_set_battery_level notifies at every set, sdk-zephyr v3.7.99-ncs2, the nRF Connect SDK v2.9.0 `omi/firmware/omi/BUILD.md` pins).
  - So with `live` or `syncing`, an `at` more than a few seconds old means the reports stopped reaching the box: the phone off the tailnet, or Plebian stopped by Android. With `out_of_range`, `at` is when the link went.
- `firmware_package`: null when this release carries no Omi firmware. Otherwise its Omi `tag`, the `model` and `firmware` revision it is built for, its `bootloaders` (the installed-bootloader SHA-256s Omi's policy at the tag approves: omi@23c002f `omi/firmware/bootloader/cv1-bootloader-policy.json` approved_boot_sha256), and its `images` (each `version`).
  - The Omi page shows **Firmware** only while the linked Omi's model and revision are the package's, the bootloader it reports is one of the package's `bootloaders`, and it does not already run it (plebian: `app/lib/link.dart` checkFirmware, Link.firmware). Same model and revision with no **Firmware** shown: it runs Plebian's build, or its bootloader is not one the package names; the app's report carries no bootloader, so the live state cannot tell which.

## The pendant

- A 25.5 mm pendant: nRF5340 Bluetooth LE chip, two T5838 microphones, 512 MB of on-board storage, a 3.7 V 150 mAh battery charged on a magnetic dock with pogo pins (omi@23c002f `docs/doc/hardware/consumer/index.mdx`, Quick specs).
- It has a Wi-Fi chip that the CV1 firmware does not turn on (omi@23c002f `docs/doc/hardware/OmiConsumer.mdx`).
- The case is sealed: no ports; updates come over Bluetooth (omi@23c002f `docs/snippets/pendant-guide.jsx`, "What's inside" and card 9).
- It reports itself as model `"Omi CV 1"`, manufacturer "Based Hardware", firmware revision `3.0.26` at this tag (omi@23c002f `omi/firmware/omi/omi.conf` CONFIG_BT_DIS_MODEL, CONFIG_BT_DIS_FW_REV_STR).
- It advertises as `Omi XXXX`: "Omi", a space and the last 4 hex digits of its chip's factory ID, which is also its Device Information serial number ("Omi" alone if the ID cannot be read), unless a name was written to it over Bluetooth (its settings service takes one); a written name is kept and advertised instead. Pendants lists it by the name it advertises (omi@23c002f `omi/firmware/omi/omi.conf` CONFIG_BT_DEVICE_NAME, CONFIG_BT_DEVICE_NAME_DYNAMIC; `omi/firmware/omi/src/lib/core/transport.c` prepare_default_device_name, settings_device_name_write_handler; `omi/firmware/omi/src/lib/core/unit_id.c` unit_id_publish).

## Pairing

- One phone link at a time: the firmware allows 1 connection (omi@23c002f `omi/firmware/omi/omi.conf` CONFIG_BT_MAX_CONN=1). Another phone or Omi's own app holding it keeps Plebian from seeing it.
- Letting Omi's app go of it: in Omi's app, the device's settings → **Forget Device** ("Omi will stop connecting to this device"); its **Disconnect Device** drops the link but keeps the Omi saved there to connect again (omi@23c002f `app/lib/pages/settings/device_settings.dart` _forgetDevice, _disconnectDevice; `app/lib/l10n/app_en.arb` forgetDeviceConfirmMessage). Muted in Omi's app: unmute it there first (see Live audio and stored audio).
- **Plebian:** the Omi page → **Pendants** asks for Android's Nearby devices permission (Location on Android 11 and older), lists each Omi in range by name and Bluetooth address, and its check pairs it; then Android asks to leave Plebian out of battery optimization; allowed, the link holds with the screen off and the app closed (plebian: `docs/plebian.md` PL-08 step 5). Omi's app asks for the same permissions (omi@23c002f `app/lib/services/devices/pairing_failure.dart` pairingBlockBeforeScan).
- **Plebian:** the app asks for no Bluetooth bond and no code; at every link it sets the Omi's clock from the phone's, reads its charging status and turns on its audio, button, battery and charging notifications (plebian: `docs/plebian.md` PL-08 step 5; `app/lib/device/omi_device.dart` link, syncTime).
- Not listed under Pendants: the Omi is off, or another phone or app holds its one link, or Bluetooth or Nearby devices is off on this phone (omi@23c002f `omi/firmware/omi/omi.conf` CONFIG_BT_MAX_CONN; `app/lib/services/devices/pairing_failure.dart`).

## Turning it on and off

- On: press the button; it buzzes once (100 ms) as it starts (omi@23c002f `omi/firmware/omi/src/main.c` play_haptic_milli(100) at boot). Omi's app words it "Press the button until Omi vibrates. A red light means it's on and ready to pair." (omi@23c002f `app/lib/l10n/app_en.arb` pairingDescOmi).
- Off: hold the button 3000 ms (3 s): the light goes out, one 100 ms buzz, and it powers down; a press wakes it (omi@23c002f `omi/firmware/omi/src/lib/core/button.c` LONG_PRESS_TIME 3000, turnoff_all play_haptic_milli(100)).
- A hold of 10 s as it starts while it charges on the dock is not a longer power-on: it starts recovery mode (omi@23c002f `omi/firmware/omi/src/safe_mode.c` SAFE_ENTRY_HOLD_MS 10000; see Recovery mode).
- It also powers itself off when the battery is critically low (see Battery and charging).

## The button and its buzzes

- A press shorter than 300 ms is a tap; a second tap within 600 ms is a double-tap; a hold of 3000 ms powers off (omi@23c002f `omi/firmware/omi/src/lib/core/button.c` TAP_THRESHOLD 300, DOUBLE_TAP_WINDOW 600, LONG_PRESS_TIME 3000).
- The Omi sends its taps to the phone only while a phone is linked (omi@23c002f `omi/firmware/omi/src/lib/core/button.c` notify_*: bt_gatt_notify on the current connection).
- While audio streams, a double-tap is first sent once the audio recorded at the tap has gone out, or 2 s after it is recognised at the latest; a send the link refuses as busy or full is tried again up to 3 times, 100 ms apart, and any other refusal drops it (omi@23c002f `omi/firmware/omi/src/lib/core/button.c` notify_double_tap, send_tap, notify_can_retry).
- The buzz motor has three lengths: 100, 300 and 500 ms (omi@23c002f `omi/firmware/omi/src/haptic.c` levels 1, 2, 3: play_haptic_milli(100), play_haptic_milli(300), play_haptic_milli(500)).
- Omi's app runs a double-tap as the action the owner picks in its device settings (end conversation unless changed; mute, star) (omi@23c002f `app/lib/pages/settings/device_settings.dart` _doubleTapActionLabel, _pickDoubleTapAction).
- **Plebian:** a double-tap in range is always a tap: written on the day's ribbon as it reaches the phone, and the app answers with the short buzz (100 ms). A single tap does nothing, so a bump can't tap (plebian: `docs/plebian.md` PL-02 step 2, PL-04; `app/lib/link.dart` attachOmi).
- **Plebian:** with no phone linked at the double-tap, Omi's own firmware gives no buzz and no tap is made; with Plebian's firmware the Omi gives itself the long buzz (500 ms), meaning the tap was not saved. The audio still records and syncs; long-pressing the line in the app later makes the tap (plebian: `firmware/long-buzz.patch`; `docs/plebian.md` PL-04).
- **Plebian:** with a phone linked, the double-tap is queued, and while audio streams sent behind its audio; a link that drops, or a send refused, before it goes out loses it with no buzz at all. No buzz does not prove a loss: a tap that reached the phone as the link dropped is saved without its short buzz, and the day's ribbon shows which. Only the app's short buzz says at once that a tap was saved (omi@23c002f `omi/firmware/omi/src/lib/core/button.c` send_tap, notify_can_retry; plebian: `firmware/long-buzz.patch`, which buzzes only when no phone is linked at the tap; `app/lib/link.dart` attachOmi).

## The light

- The firmware sets the light every 1 s (omi@23c002f `omi/firmware/omi/src/main.c` set_led_state, the main loop's k_msleep(1000)):
  - Solid blue: linked to a phone. Solid red: no phone (recording to its storage). Both off the charger (set_led_state: blue = is_connected, red = !is_connected). Off: powered off.
  - Red on one second, off the next (blue in the off second while a phone is linked; green steady while it charges): its clock has not been set, so stored audio is stamped with time since power-on (see Live audio and stored audio). The next link sets it.
  - Green blinking, with blue or red between: charging.
  - Solid green: on the dock with the level at 98% or more (BATTERY_FULL_THRESHOLD_PERCENT 98). On the dock the level holds at the last reading before it was docked (unless it started up on the dock), so a pendant docked below 98% blinks green until it leaves the dock (omi@23c002f `omi/firmware/omi/src/main.c`; `omi/firmware/omi/src/battery.c` battery_soc_policy; `omi/firmware/omi/src/lib/core/transport.c` broadcast_battery_level).
- Powered off and set on the dock, it flashes green once, dim (10%), for 300 ms, and stays off to charge; a press during the flash starts it. Taken off the dock it stays dark (omi@23c002f `omi/firmware/omi/src/dock_wake.c` DOCK_WAKE_ACK_MS 300, DOCK_WAKE_LED_DUTY_PCT 10, play_dock_ack, DOCK_WAKE_ACTION_SILENT_REARM; `docs/snippets/pendant-guide.jsx` card 7, "Brief dim green (when off)").
- A short red flash (50 ms) once a second and nothing else: recovery mode (omi@23c002f `omi/firmware/omi/src/safe_mode.c` safe_mode_run). Not the unset clock, which is red a full second at a time.
- Omi's guide: "Solid blue: Connected. Not proof that audio is reaching the phone." Solid red: "No phone. Saving to memory, which is fine." (omi@23c002f `docs/snippets/pendant-guide.jsx`, card 7). Its "Solid green: Charged." reads the light as full; the firmware's rule is the one above.
- **Plebian:** blue is not proof that audio reaches the box either; the Omi page's `live` and the ribbon filling while the owner talks are (plebian: `docs/plebian.md` PL-02).

## Recovery mode

- The firmware's recovery mode (SAFE): it starts only Bluetooth with its firmware-update service and Device Information, holds the microphone off and records nothing (omi@23c002f `omi/firmware/omi/src/safe_mode.c` safe_mode_run "BLE DFU only"; `omi/firmware/omi/src/lib/core/transport.c` transport_start_safe).
- It starts there when the button is held 10 s (SAFE_ENTRY_HOLD_MS 10000) as it powers on while it charges on the dock (the charger reporting charging throughout the hold; on the dock but not charging, it starts normally), or by itself after more than 3 starts in a row that crashed before 60 s of running well (omi@23c002f `omi/firmware/omi/src/safe_mode.c` safe_mode_boot, safe_mode_early_boot, safe_mode_poll; `omi/firmware/docs/safe-mode.md`; `omi/firmware/omi/Kconfig` OMI_SAFE_MODE_BOOT_LIMIT default 3, OMI_SAFE_MODE_GOOD_UPTIME_S default 60).
- Leaving it: let go of the button, then hold it about 3 s: it powers off, and the next press starts it normally; any power cycle leaves it too (omi@23c002f `omi/firmware/omi/src/safe_mode.c` safe_mode_run, three one-second samples held; safe_mode_early_boot_apply "a user power cycle always leaves SAFE").
- Back in recovery mode on its own after that: it is crashing at start; Omi's help center is the next step (help.omi.me).
- In recovery mode it advertises its default `Omi XXXX` name even when a name was written to it (omi@23c002f `omi/firmware/omi/src/lib/core/transport.c` transport_start_safe).
- **Plebian:** not proven on a real pendant: whether Pendants lists one in recovery mode (its advertisement names the audio service, as a running Omi's does: omi@23c002f `omi/firmware/omi/src/lib/core/transport.c` bt_ad), and what the Omi page shows; it serves no audio, so the app cannot link it for audio.

## Live audio and stored audio

- It records Opus audio and sends it to the linked phone as it records (omi@23c002f `omi/firmware/omi/omi.conf` CONFIG_OMI_CODEC_OPUS; `omi/firmware/omi/src/lib/core/transport.c` pusher).
- With no phone linked, or a phone linked that is not taking audio, it writes the audio to its own storage instead (omi@23c002f `omi/firmware/omi/src/lib/core/transport.c` write_to_storage when not subscribed).
- After 10 s of quiet (CONFIG_OMI_VAD_HOLD_MS 10000) recording pauses and the microphone's own detector listens; a loud enough sound starts it again, so very quiet sounds and the first moment of speech can be missed (omi@23c002f `omi/firmware/omi/omi.conf`; `omi/firmware/omi/src/mic.c`; `docs/snippets/pendant-guide.jsx` card 5).
- Stored audio is stamped with the Omi's clock, which a phone sets at each link; recorded before any phone ever set it, it is stamped with time since power-on (omi@23c002f `omi/firmware/omi/src/lib/core/custody.h` omi_record_timestamp; `omi/firmware/omi/src/lib/core/transport.c` time sync).
- Storage holds about 1.5 days of audio, more than a charge lasts (omi@23c002f `docs/snippets/pendant-guide.jsx` card 8, an estimate from the design).
- A mute set from Omi's app is kept by the Omi across restarts and stops both sending and storing (omi@23c002f `omi/firmware/omi/src/lib/core/capture_mute.c`; `omi/firmware/omi/src/main.c` capture_mute_apply_runtime, issue #5054).
- **Plebian:** the app sends the audio to the server as it arrives; back in range it links again by itself, syncs what the Omi stored, and deletes each recording from the Omi only once the server holds it; the Omi page reads `syncing` with the count waiting (plebian: `docs/plebian.md` PL-02 step 4, PL-08 step 5; `app/lib/link.dart` syncStorage).
- **Plebian:** synced audio lands at the time it was said; a recording stamped with time since power-on lands at the sync time less its length (plebian: `app/lib/device/omi_device.dart`, `app/lib/device/omi_protocol.dart` ringRecordTimestamp).
- **Plebian:** the app neither reads nor changes the Omi's mute. A pendant muted from Omi's app stays muted under Plebian: unmute it in Omi's app before forgetting it there (plebian: `app/lib/device/omi_protocol.dart`, of the settings service only the charging status).

## Battery and charging

- How long a charge lasts, two figures for two conditions:
  - Omi's own figure, as Plebian's spec records it: 10 to 14 hours of recording per charge, recording offline (plebian: `docs/plebian.md` PL-07 and its Sources, from omi.me).
  - Omi's pendant guide at the pinned release: 150 mAh, about a day of use; about 17 to 20 hours if it never pauses for quiet; "estimates from the design and past measurements, not field data" (omi@23c002f `docs/snippets/pendant-guide.jsx`, "What's inside" and card 8).
  - Either way the battery runs out before the storage fills (omi@23c002f `docs/snippets/pendant-guide.jsx` card 8).
- The level is read every 5 s while linked and every 10 s while not (omi@23c002f `omi/firmware/omi/src/lib/core/transport.c` BATTERY_REFRESH_INTERVAL_CONNECTED 5000, BATTERY_REFRESH_INTERVAL_DISCONNECTED 10000).
- Off the charger, 3 readings in a row below 3500 mV power it off (omi@23c002f `omi/firmware/omi/src/lib/core/battery_guard.h` BATTERY_CRITICAL_MV 3500, BATTERY_CRITICAL_SAMPLES 3).
- On the dock the reported level holds at the last reading before it was docked; started up on the dock, it is read off the charging curve from the voltage under charge, which is not the charge left; it reads again once off the dock (omi@23c002f `omi/firmware/omi/src/battery.c` battery_soc_policy).
- The Omi says whether it is charging: one byte, 1 while charging, read at a link and sent at each change (omi@23c002f `omi/firmware/omi/src/lib/core/transport.c` settings_charging_status_read_handler, notify_charging_status).
- Charging is on the magnetic dock; not charging is often the dock or cable not seated (omi@23c002f `docs/snippets/pendant-guide.jsx`, "When a user says"). Omi's app's charging help: an article in its in-app help where it has one, else the page omi.me/pages/charging-omi (omi@23c002f `app/lib/pages/settings/device_settings.dart` _openChargingHelp).
- Omi's app notifies once when a level the Omi sends is below 20%, again after a level above 20%, and again at a link that reads below 20%; it shows no level, and gives no notification, for a reading below 20% while charging or a reading of 5% or less not yet seen falling, both of which it treats as a stale reading (omi@23c002f `app/lib/providers/device_provider.dart` _noteLowBattery, the link's battery read; `app/lib/services/devices/battery_display_policy.dart` BatteryDisplayPolicy lowWhileCharging 20, nearEmpty 5).
- **Plebian:** a phone notification, **Omi** and **Battery** with the level, once each time a level the linked Omi sends drops below 20%, with the app closed too; again only after a level above 20%, or once the app takes up the Omi afresh (the app started, or a pendant paired); tapping it opens the Omi page, which shows the level. A level sent while charging is not told (plebian: `app/lib/link.dart` batteryLow; `app/lib/ui/admin.dart` OmiPane).
- **Plebian:** while it charges the Omi page reads `live · charging` and shows no **Battery**, since the level on the dock is the held one; **Battery** comes back with the first level off the dock (plebian: `app/lib/ui/admin.dart` OmiPane).

## Firmware and its update

- Omi's firmware updates arrive over Bluetooth through the app; the new image goes to a separate flash chip and is swapped in on restart (omi@23c002f `docs/doc/hardware/OmiConsumer.mdx` Firmware; `docs/snippets/pendant-guide.jsx` card 9).
- Omi's app starts an update at 30% battery or more, or while charging; uploads one request at a time and erases the Omi's app settings; counts it installed only when the Omi comes back on it within three minutes; and warns not to close the app or turn the Omi off meanwhile (omi@23c002f `app/lib/utils/firmware_update_battery.dart`; `app/lib/pages/home/firmware_mixin.dart` eraseAppSettings, pipelineDepth 1; `app/lib/utils/firmware_install_verification.dart`; `app/lib/l10n/app_en.arb` firmwareUpdateWarning).
- The Omi keeps its mute, its clock's last setting and a name written to it as app settings (omi@23c002f `omi/firmware/omi/src/lib/core/capture_mute.c` app_settings_save_muted; `omi/firmware/omi/src/rtc.c` app_settings_save_rtc_epoch; `omi/firmware/omi/src/lib/core/transport.c` app_settings_save_device_name). Whether the update's settings erase clears them at this release is not settled here. A clock it clears is set again at the next link, which follows the install.
- **Plebian:** its firmware is Omi's release at the pinned tag with one change: a double-tap with no phone linked plays the 500 ms buzz; everything else is Omi's (plebian: `firmware/long-buzz.patch`; `docs/plebian.md` PL-06).
- **Plebian:** the Omi page shows **Firmware** (`PLEBIAN · <revision>`) only while the linked Omi is the package's model and revision, reports a bootloader the package names, and does not run it; its install circle shows at 30% battery or more, or while it charges, as Omi's app allows; the install runs Omi's app's update, settings erase included; while it installs the upload fills as a level; the Omi restarts on the new image and links again by itself, and the section goes (plebian: `docs/plebian.md` PL-06; `app/lib/link.dart` installFirmware; `app/lib/device/smp.dart`).
- An update that uploads while the Omi comes back on its old firmware: Omi's app holds that release back for that CV1 pendant on that phone and shows the pendant as on its newest supported firmware. Its message that the pendant still works on its current firmware, and to contact support rather than update again, shows only where the release is not held (its rollback page, its developer flash page). Some CV1 pendants' bootloader drops an image uploaded over Bluetooth, and no safe repair over Bluetooth has been found (omi@23c002f `app/lib/pages/home/firmware_mixin.dart` _verifyInstallation, firmwareNotInstalledMessage, FirmwareUpdateHold; `app/lib/pages/home/firmware_update.dart` holdsReleaseNotInstalled, firmwareNewestSupportedForDevice; `app/lib/l10n/app_en.arb` firmwareUpdateNotInstalledCv1Message; `omi/firmware/docs/cv1-manufacturing-and-field-recovery.md` "Fielded stock 3.0.21 units").
- The firmware at this tag reports the SHA-256 of its installed bootloader (diagnostics characteristic 19B10043); a missing or failed reading means unknown, not a bad bootloader. Omi's app sends it with its firmware lookup, and Omi's servers decide (omi@23c002f `omi/firmware/docs/gatt-map.md` "Installed bootloader identity"; `app/lib/utils/bootloader_fingerprint.dart`; `app/lib/backend/http/api/device.dart` latestFirmwareVersionUri).
- The tag's policy approves 2 installed bootloaders: `6cfd4a70…`, the loader the tag builds (Omi's 3.0.19 release's), and `c80cf2fd…`, the factory loader of 3.0.7 and 3.0.8; of the loaders Omi's audit measured in its releases from 3.0.2 to 3.0.24, every other one is not approved (omi@23c002f `omi/firmware/bootloader/cv1-bootloader-policy.json` approved_boot_sha256; `omi/firmware/docs/cv1-bootloader.md`; `omi/firmware/docs/cv1-bootloader-release-audit.md`).
- **Plebian:** a pendant whose bootloader the package does not name, or which reports none, is offered nothing: no **Firmware**, whichever other of Omi's loaders it runs: the phone asks only with a bootloader it read, the server answers the package and its images only to one the package names, and the page shows only an offer whose link measured one (plebian: `app/lib/link.dart` checkFirmware, Link.firmware; `server/api/API.md`).
- **Plebian:** an update belongs to the link it began on: a drop while it uploads ends it as **Failed** with nothing more written, and the next link's own check offers it again; another Omi attached ends it too, with nothing more written to the first, and the page shows the attached Omi's own check (plebian: `app/lib/device/smp.dart` dfu; `app/lib/link.dart` installFirmware).
- For fielded pendants on Omi's stock 3.0.21 bootloader, Omi's firmware documents recommend a controlled wired bootloader reflash, or a return where that cannot be done, and no further updates over Bluetooth; for an owner that goes through Omi's support (help.omi.me) (omi@23c002f `omi/firmware/docs/cv1-manufacturing-and-field-recovery.md` "Fielded stock 3.0.21 units"; `omi/firmware/docs/cv1-bootloader.md`).
- **Plebian:** an install that does not take shows **Failed** on **Firmware**, with its install circle again, once the Omi is linked; an Omi that does not come back shows no **Firmware** until it links again. When the Omi restarted (it buzzes once as it starts) and came back on its old firmware, Omi's support is the next step (help.omi.me); a **Failed** with the Omi not restarted (no start buzz) can be installed again (plebian: `app/lib/link.dart` installFirmware; `app/lib/ui/admin.dart` OmiPane).
- **Plebian:** a release CI could not build the package for carries none: `firmware_package` is null and nothing is offered (plebian: `docs/plebian.md` PL-06).
- Moving the pin to a newer Omi release is a change the weekly brief proposes (plebian: `docs/plebian.md` PL-06).

## Range

- The link is Bluetooth LE between the Omi and the phone; Omi's docs at this tag give no distance. Out of range shows on the Omi page as `out of range`, and the light turns red (omi@23c002f `omi/firmware/omi/src/main.c` set_led_state; plebian: `app/lib/ui/admin.dart`).
- The Omi asks the phone for a link that exchanges packets every 45-60 ms and is given up after 6 s without one, and every 15 ms while the phone reads its stored audio; the phone decides what the link runs at. When the phone takes the Omi's asking, `out of range` shows 6 s after the Omi's last packet reached it (omi@23c002f `omi/firmware/omi/omi.conf` CONFIG_BT_PERIPHERAL_PREF_MIN_INT 36, CONFIG_BT_PERIPHERAL_PREF_MAX_INT 48, CONFIG_BT_PERIPHERAL_PREF_TIMEOUT 600, in Bluetooth's units of 1.25 ms and 10 ms; `omi/firmware/omi/src/lib/core/transport.c` steady_conn_params, fast_conn_params interval 12, transport_set_bulk_sync).
- Out of range it keeps recording to its storage; back in range Plebian links again by itself and syncs (see Live audio and stored audio).
- The phone reaches the box over the owner's tailnet at home and away; the Omi needs only the phone (plebian: `docs/plebian.md` PL-07).

## When something is off

- Nothing lands while talking: read `live`. `out_of_range` → is the Omi on (a press buzzes), Bluetooth on, Plebian not stopped by the phone's battery settings? Linked but nothing lands → was it muted from Omi's app (above)? `live` with an `at` more than a few seconds old → the phone's reports are not reaching the box (see The live block).
- Light red one second, off the next: its clock is not set; linking to the phone sets it.
- A short red flash once a second: recovery mode (see Recovery mode).
- Conversations land late: recorded out of range and synced on the next link, at the time they were said.
- It died early: busy days drain it faster, and it powers itself off when critically low.
- Solid green never shows on the dock: it was docked below 98%; it blinks green while charging (see The light).
- One dim green flash on the dock, then dark: it is powered off and charging; a press starts it (see The light).
- Double-tap gave no buzz: most likely the tap was not saved; the day's ribbon shows whether it was. No phone was linked (Omi's firmware only: Plebian's gives the long buzz then), or the link dropped, or the send was refused, around the tap, on either firmware. Only the app's short buzz says at once that a tap was saved (see The button and its buzzes).
- Double-tap gave a long buzz: Plebian's firmware with no phone linked at the tap; the tap was not saved, the audio was.
- Pendants does not list it: another phone or Omi's app holds its one link, it is off, or Bluetooth or Nearby devices is off.
- **Plebian:** of the Omi's own diagnostics the app reads only its bootloader's SHA-256, for **Firmware**, and does not report it, so the app's report is all Plebian knows of the Omi. Omi's firmware serves a diagnostics service and Omi's app has a **Diagnostics** row that sends a pendant's disconnect history and Bluetooth log to Omi's support (omi@23c002f `omi/firmware/omi/src/lib/core/transport.c` diagnostics_service; `app/lib/pages/settings/device_settings.dart` Diagnostics; `app/lib/pages/settings/device_diagnostics.dart` _sendToSupport).
