# Notices

Plebian is licensed under the GNU Affero General Public License v3.0 (`LICENSE`).

It builds on the following work, each under its own license:

- **Omi** (Based Hardware Contributors) — MIT. Plebian's Omi device layer ports the protocol handling from Omi's app at commit f2f8bbc4 (`app/lib/services/devices/`: UUIDs, frame reassembly, button codes, codec ids, the three storage flows; into `app/lib/device/`, attribution in each file's header), its optional firmware change patches Omi's firmware (`omi/firmware/`; `firmware/long-buzz.patch`, built by Omi's own release scripts at the pinned tag, and the host oracle compiles the tag's `button.c`, `button.h` and `omi.conf`, copied with Omi's licence into `tests/firmware/omi/`), the firmware update ports Omi's app's (`app/lib/pages/home/firmware_mixin.dart`, `app/lib/utils/firmware_install_verification.dart`; into `app/lib/device/smp.dart` and `app/lib/link.dart`), and the Omi simulator (`tests/fixtures/omi/`) ports firmware logic from `omi/firmware/omi/src/lib/core/` (transport.c fragmentation, custody.c record packing and advance rules, storage.c ring protocol, button.c, haptic.c) and the storage wire shapes Omi's app parses (`app/lib/services/devices/`, `app/lib/services/wals/`). https://github.com/BasedHardware/omi
- **Flutter packages** (each under its own license, used unmodified; none vendored): universal_ble (BSD-3-Clause), biometric_signature (MIT), material_ui, flutter_local_notifications, flutter_secure_storage, mobile_scanner, just_audio, http, web_socket_channel, path_provider, crypto (BSD-3-Clause / MIT / Apache-2.0).
- **mautrix-gmessages / libgm** (Tulir Asokan and contributors) — AGPL-3.0. The texts link runs libgm in process (`go.mau.fi/mautrix-gmessages/pkg/libgm`, v0.2611.0), modelled on the bridge's own Google login (`pkg/connector/login.go`). The fake Google Messages (`tests/fixtures/texts/`) ports libgm's pairing emoji lists and key-derivation constant (`pkg/libgm/pair_google.go`) and mirrors its UKEY2 derivation from the phone's side. https://github.com/mautrix/gmessages
- **zerolog** (Olivier Poitrey) — MIT; **go.mau.fi/util** (Tulir Asokan) — MPL-2.0; **google/uuid** (Google) — BSD-3-Clause; **protobuf-go** (The Go Authors) — BSD-3-Clause. libgm's own dependencies.
- **Ponytail** (Dietrich Gebert) — MIT. The build's decision ladder is adapted from it. https://github.com/DietrichGebert/ponytail
- **Playwright MCP** and **Playwright** (Microsoft) — Apache-2.0. Shipped unmodified in each release's browser bundle. https://github.com/microsoft/playwright-mcp
- **Node.js** (OpenJS Foundation and contributors) — MIT. The official build, checked against nodejs.org's checksum, shipped in the browser bundle. https://nodejs.org
- **Chromium** (The Chromium Authors) — BSD-3-Clause and the licenses of its components (listed in its `chrome://credits`). Chrome for Testing as Playwright pins it, shipped unmodified in the browser bundle. https://www.chromium.org
- **MCP Go SDK** (Model Context Protocol contributors) — Apache-2.0 / MIT. https://github.com/modelcontextprotocol/go-sdk
- **sherpa-onnx** (k2-fsa) — Apache-2.0. https://github.com/k2-fsa/sherpa-onnx
- **libopus** (Xiph.Org Foundation and contributors) — BSD-3-Clause. Linked statically into the server to decode the Omi's audio. https://opus-codec.org
- **restic** — BSD-2-Clause. https://github.com/restic/restic
- **Tailscale** (Tailscale Inc. and contributors) — BSD-3-Clause. The server joins the owner's tailnet through its embedded library, tsnet. https://github.com/tailscale/tailscale
- **bubblewrap** (its contributors) — LGPL-2.0-or-later. Copied unmodified from the build runner's Ubuntu 22.04 package into the release and run as the tools sandbox. https://github.com/containers/bubblewrap
- **go-imap, go-sasl, go-message, go-smtp, go-ical** (Simon Ser and contributors) — MIT. The mail feed's IMAP client and the calendar feed's iCalendar decoder; go-smtp serves the build's mail fixture. https://github.com/emersion
- **rrule-go** (Teambition) — MIT. Calendar recurrence expansion. https://github.com/teambition/rrule-go
- **modernc.org/sqlite** (the modernc authors) — BSD-3-Clause. The store. https://gitlab.com/cznic/sqlite
- **coder/websocket** (Coder) — ISC. https://github.com/coder/websocket
- **go-qrcode** (Tom Harwood) — MIT. The pairing code. https://github.com/skip2/go-qrcode
- **gozxing** (Daisuke Makiuchi; a port of ZXing) — MIT. Decodes the printed pairing code in its probe (`tests/probes/qr`); not shipped. https://github.com/makiuchi-d/gozxing
- **wordfreq** (Robyn Speer) — data CC-BY-SA 4.0, code Apache-2.0. The English word frequencies the grammar prices words by (`server/grammar/wordfreq_en.tsv.gz`). https://github.com/rspeer/wordfreq
- **poppler** (pdftotext) — GPL-2.0-or-later. Used from the host when installed; not shipped.
- **Plebian Dial Wide** — a modified version of Routed Gothic Wide, © 2017 Darren Embry (github.com/dse/routed-gothic), SIL Open Font License 1.1; renamed because "Routed Gothic" is a Reserved Font Name, vertical metrics changed (`app/assets/fonts/plebian_dial_wide/FONTLOG.md`, with `OFL.md` beside it). The repository's wordmark image is set in Monarcha (Isaco Type, commercial) and is not part of the app.

Speech models (transcription, segmentation, speaker embeddings) are downloaded at install with their licenses recorded beside them.
- **Nordic nRF Connect Device Manager** (Nordic Semiconductor ASA; the Android library Apache-2.0, its Flutter plugin mcumgr_flutter BSD-3-Clause). The app's firmware update ports the SMP upload and the confirm-only upgrade of its Android library (`FirmwareUpgradeManager` tasks, `ImageUploader`/`Uploader`, `McuMgrBleTransport`), the library Omi's app updates the Omi with. https://github.com/NordicSemiconductor/Android-nRF-Connect-Device-Manager
- **The Omi firmware package** a release carries is Omi's firmware (MIT) built with the nRF Connect SDK v2.9.0 (Nordic Semiconductor ASA, LicenseRef-Nordic-5-Clause, for use on Nordic devices such as the Omi's nRF5340), Zephyr and MCUboot (Apache-2.0), in Zephyr's CI image (Apache-2.0, https://github.com/zephyrproject-rtos/docker-image).
- **fxamacker/cbor** (Faye Amacker) — MIT. The Omi simulator's SMP server encodes and decodes with it (`tests/fixtures/omi/smp.go`). https://github.com/fxamacker/cbor
- **AWS Signature Version 4 test suite** (Amazon.com, Inc. or its affiliates; in aws-c-auth, `tests/aws-signing-test-suite/v4`) — Apache-2.0. Eighteen of its signed requests, with the signatures AWS computed for them, are copied into the S3 fixture's test (`tests/fixtures/s3/sigv4_test.go`); not shipped. https://github.com/awslabs/aws-c-auth
