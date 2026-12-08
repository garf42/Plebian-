// n.firmware in the app: the Omi page's firmware card and the update it runs, over the
// device seam with an Omi's SMP server in memory (support/mem_smp.dart; the Omi simulator
// serves the same in fixture_seam_test.dart).
import 'dart:async';
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/device/omi_protocol.dart';
import 'package:plebian/device/smp.dart';
import 'package:plebian/link.dart';

import '../support/fakes.dart';
import '../support/mem_smp.dart';
import '../support/mem_transport.dart';

class Rig {
  Rig(this.api, this.link, this.t, this.smp, this.image, this.hash);
  final FakeApi api;
  final Link link;
  final MemTransport t;
  final MemSmp smp;
  final Uint8List image, hash;
}

/// A linked Omi of [model] on [firmware] serving [boot] as its bootloader identity (null: none;
/// empty: the default, the tag's release loader measured), and a server whose release carries
/// Plebian's build of 3.0.24 when [packaged], its tag approving [bootloaders] (GET
/// /v1/firmware's body without the key when null).
Future<Rig> rig(
    {String firmware = '3.0.24',
    String model = 'Omi CV 1',
    bool packaged = true,
    bool running = false,
    List<int>? boot = const [],
    List<String>? bootloaders = approvedBootSha256}) async {
  final (image, hash) = signedImage('3.0.24', List.generate(10000, (i) => i * 7 & 0xFF));
  final (stock, stockHash) = signedImage('3.0.24', List.generate(9000, (i) => i * 3 & 0xFF));
  final api = FakeApi();
  if (packaged) {
    api.routes['GET /v1/firmware'] = {...MemSmp.meta('3.0.24', hash, image.length), 'bootloaders': bootloaders}
      ..removeWhere((k, v) => v == null);
    api.blobs['/v1/firmware/images/0'] = image;
  }
  final t = MemTransport(firmware: firmware, model: model)..onStorage = (_) {};
  if (boot == null || boot.isNotEmpty) t.boot = boot;
  final smp = MemSmp(t, running: running ? hash : stockHash, runningVersion: firmware);
  expect(stock, isNotEmpty);
  final link = Link(api: api, dir: Directory.systemTemp.createTempSync('plebian'), notifier: FakeNotifier());
  await link.attachOmi(t);
  await link.checkFirmware();
  return Rig(api, link, t, smp, image, hash);
}

void main() {
  test('the card offers the package only to the Omi it is built for, and not once it runs it', () async {
    expect((await rig()).link.firmware?.version, '3.0.24');
    expect((await rig()).link.firmware?.tag, 'Omi_CV1_v3.0.24');
    expect((await rig(firmware: '3.0.23')).link.firmware, isNull, reason: 'another firmware revision');
    expect((await rig(model: 'Omi DevKit 2')).link.firmware, isNull, reason: 'another model');
    expect((await rig(packaged: false)).link.firmware, isNull, reason: 'a release CI built no package for');
    expect((await rig(running: true)).link.firmware, isNull, reason: 'the Omi already runs it');
  });

  // n.app_device D12 kill test: the package goes only to an Omi whose measured bootloader the
  // tag's policy approves (Omi_CV1_v3.0.26 cv1-bootloader-policy.json approved_boot_sha256); on
  // another loader an uploaded image can be erased instead of installed (cv1-bootloader.md), and
  // unknown is not approved (gatt-map.md: failure is unknown eligibility).
  test("the card offers the package only to an Omi on a bootloader the package's tag approves", () async {
    for (final sha in approvedBootSha256) {
      expect((await rig(boot: bootIdentity(sha))).link.firmware?.version, '3.0.24', reason: 'approved loader $sha');
    }
    final unapproved = bootIdentity('ab' * 32); // the measured digest of Omi's own parser test
    expect((await rig(boot: unapproved)).link.firmware, isNull, reason: 'a loader the policy does not approve');
    for (final status in [0, 2, 3, 4]) {
      expect((await rig(boot: bootIdentity(buildBootSha256, status: status))).link.firmware, isNull, reason: 'status $status: not measured');
    }
    expect((await rig(boot: bootIdentity(buildBootSha256).sublist(0, 43))).link.firmware, isNull, reason: 'a value that fails a check');
    expect((await rig(bootloaders: const [])).link.firmware, isNull, reason: 'a package that names no approved loader');
    expect((await rig(bootloaders: null)).link.firmware, isNull, reason: 'a package whose body has no bootloaders');
    expect((await rig(bootloaders: [buildBootSha256.toUpperCase()])).link.firmware, isNull, reason: 'the seam names lowercase hex');
    final none = await rig(boot: null);
    expect(none.link.firmware, isNull, reason: 'a firmware that serves no bootloader identity: unknown');
    expect(none.link.omiConnected, isTrue, reason: 'the link is set up all the same');
    expect(none.t.subscribed, containsAll([audioData, buttonTrigger, storageData, smpChar]));
    expect(none.t.writesTo(timeWrite), hasLength(1), reason: 'the time sync after it');
  });

  // n.app_device D18 kill test: the server answers only a phone naming a bootloader the
  // package names (server/api firmware), as Omi's servers take bootloader_sha256
  // (Omi_CV1_v3.0.26 app/lib/backend/http/api/device.dart, sent only when valid).
  test('the phone asks for the package with the bootloader its link measured, and without one asks nothing', () async {
    final r = await rig();
    expect(r.api.queries['/v1/firmware'], {'bootloader': buildBootSha256});
    for (final boot in [null, bootIdentity(buildBootSha256, status: 2)]) {
      final none = await rig(boot: boot);
      expect(none.api.reads, isNot(contains('/v1/firmware')), reason: 'an unknown loader: $boot');
      expect(none.link.firmware, isNull);
    }
  });

  test("an offer is the attached Omi's: attaching another withdraws it until that one's own link offers", () async {
    final r = await rig();
    expect(r.link.firmware, isNotNull);
    final other = MemTransport(firmware: '3.0.24', model: 'Omi CV 1')
      ..onStorage = (_) {}
      ..boot = bootIdentity('ab' * 32)
      ..inRange = false;
    unawaited(r.link.attachOmi(other));
    await Future<void>.delayed(Duration.zero);
    expect(r.link.firmware, isNull, reason: 'the offer went with the Omi it was made for');
    other.setConnected(true);
    await r.link.changed.firstWhere((_) => r.link.omiConnected);
    await r.link.checkFirmware();
    expect(r.link.firmware, isNull, reason: 'the new Omi runs an unapproved loader');
  });

  test("install runs Omi's update and the Omi comes back on the package", () async {
    final r = await rig();
    r.smp.asked.clear(); // the card's own checks
    final connects = r.t.connects;
    final progress = <double>[];
    r.link.changed.listen((_) {
      final f = r.link.firmware;
      if (f != null && f.installing) progress.add(f.progress);
    });
    await r.link.installFirmware();
    expect(r.link.firmware, isNull, reason: 'installed: nothing left to offer');
    expect(r.smp.running, r.hash);
    // The library's order for confirm-only with app settings erased (Validate, Upload,
    // EraseStorage, Confirm, Reset), then the image list read afresh after the restart.
    final uploads = r.smp.asked.where((a) => a.startsWith('upload')).toList();
    expect(r.smp.asked, ['params', 'list', ...uploads, 'erase', 'confirm', 'reset', 'list']);
    expect(uploads.length, greaterThan(1));
    expect(uploads.first, 'upload 0');
    expect(r.smp.oversized, 0, reason: 'every ATT write fits MTU - 3');
    expect(r.smp.longest, lessThanOrEqualTo(2475), reason: "every SMP packet fits the device's reassembly buffer");
    for (final u in uploads.skip(1)) {
      expect(int.parse(u.split(' ')[1]) % uploadAlignment, 0, reason: 'chunks keep 4-byte alignment');
    }
    expect(progress.last, 1.0);
    expect(r.smp.overlapped, 0, reason: 'one SMP request in flight');
    expect(r.t.connects - connects, 1, reason: 'the link is asked for only once the restart dropped it');
  });

  test("a relink's firmware check still asking the server sends its request after the update's", () async {
    final r = await rig();
    r.smp.asked.clear();
    final check = r.link.checkFirmware();
    await r.link.installFirmware();
    await check;
    expect(r.smp.overlapped, 0, reason: 'one SMP request in flight on the link');
    expect(r.smp.running, r.hash);
    expect(r.link.firmware, isNull);
  });

  test('an update the Omi does not come back on is not counted installed', () async {
    final r = await rig();
    r.smp.refuseBoot = true;
    await r.link.installFirmware();
    expect(r.link.firmware?.failed, isTrue);
    expect(r.link.firmware?.installing, isFalse);
    // n.app_device D19 kill test: the Omi came back on a new link; the card's offer is that
    // link's own, so the circle installs again.
    r.smp.refuseBoot = false;
    await r.link.installFirmware();
    expect(r.smp.running, r.hash, reason: 'installed on the retry');
    expect(r.link.firmware, isNull);
  });

  test('the update waits for the battery Omi\'s app asks for', () async {
    final r = await rig();
    r.link.omi!.battery = firmwareMinBattery - 1;
    r.smp.asked.clear();
    await r.link.installFirmware();
    expect(r.smp.asked, isEmpty);
  });

  // n.firmware D13 kill test: Omi's app starts an update while the Omi charges at any level
  // (omi@2fd0a9d app/lib/utils/firmware_update_battery.dart canStartFirmwareUpdate).
  test('a charging Omi below the battery line updates', () async {
    final r = await rig();
    r.link.omi!
      ..battery = firmwareMinBattery - 1
      ..charging = true;
    r.smp.asked.clear();
    await r.link.installFirmware();
    expect(r.smp.asked, isNotEmpty, reason: 'the update started on the charger');
    expect(r.link.firmware, isNull, reason: 'and the Omi came back on the package');
  });

  test('chunk sizes are the library\'s', () {
    // First packet: 8 header + map 2 + "data" 5 + "off" 4 + off 1 + "len" 4 + len 3 + "sha" 4 + 2 + 32.
    expect(chunkSize(2475, 0, 10000, 0), (2475 - 65 - 3) ~/ 4 * 4);
    expect(chunkSize(2475, 2404, 10000, 0), (2475 - 22 - 3) ~/ 4 * 4);
    expect(chunkSize(2475, 9000, 10000, 0), 1000, reason: 'the last chunk is what is left');
  });
}
