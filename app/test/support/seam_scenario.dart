// The app's halves of A05 and A06 at the device seam, against the Omi
// simulator (tests/fixtures/omi) and a stand-in server. The app runs its own
// code from Boot down: Link, OmiDevice, the protocol, SimTransport.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/device/smp.dart';
import 'package:plebian/main.dart';
import 'package:plebian/model.dart';
import 'package:plebian/services.dart';

import 'fake_server.dart';
import 'fakes.dart';
import 'mem_smp.dart';

/// A paired app on [server] whose Omi is the simulator at [omi].
Boot seamBoot(FakeServer server, Uri omi) {
  final vault = MemoryVault()
    ..m['server'] = server.base.toString()
    ..m['token'] = 'tok'
    ..m['omi'] = 'sim';
  return Boot(
    vault: vault,
    signer: FakeSigner(),
    dir: () async => Directory.systemTemp.createTempSync('plebian'),
    notifier: FakeNotifier(),
    player: FakePlayer(),
    sim: omi,
    service: () async {},
  );
}

Future<bool> _poll(Future<bool> Function() test, {Duration within = const Duration(seconds: 30)}) async {
  final end = DateTime.now().add(within);
  while (!await test()) {
    if (DateTime.now().isAfter(end)) return false;
    await Future<void>.delayed(const Duration(milliseconds: 200));
  }
  return true;
}

Future<void> a05DoubleTap(FakeServer server, OmiControl omi) async {
  expect(await _poll(() async => ((await omi.state())['subscribed'] as List? ?? const []).contains('23ba7925-0000-1000-7450-346eac492e92')), isTrue,
      reason: 'the app subscribes to the button');
  expect(await omi.doubleTap(), {'heard': true});
  expect(await server.until(() => server.sent('/v1/taps').isNotEmpty), isTrue, reason: 'a double-tap posts a tap');
  expect(server.sent('/v1/taps').single.json['how'], 'omi');
  expect(await _poll(() async => (await omi.writes()).any((w) => w['note'] == 'haptic 100 ms')), isTrue, reason: 'and buzzes 100 ms');
}

Future<void> a06OutOfRange(FakeServer server, OmiControl omi, AppModel m) async {
  final taps = server.sent('/v1/taps').length;
  final haptics = (await omi.writes()).where((w) => '${w['note']}'.startsWith('haptic')).length;
  await omi.range(false);
  expect(await _poll(() async => !m.link.omiConnected), isTrue);
  expect(await omi.doubleTap(), {'heard': false});
  // Out of range the Omi's clock runs 37 minutes ahead of the phone's (A06's server half takes the same skew).
  await omi.clock(DateTime.now().add(const Duration(minutes: 37)).millisecondsSinceEpoch);
  final heard = DateTime.now().millisecondsSinceEpoch;
  final talk = await omi.talk([
    {'speaker': 'a', 'text': 'the twenty foot culvert pipe is three forty', 'pause_ms': 0},
  ]) as Map;
  await Future<void>.delayed(Duration(milliseconds: (talk['duration_ms'] as num).toInt() + 500));
  final stored = await omi.storage();
  expect((stored['write_seq'] as num) > (stored['read_seq'] as num), isTrue, reason: 'out of range, the Omi records to storage');
  await omi.range(true);
  expect(await server.until(() => server.sent('/v1/audio/files').isNotEmpty, within: const Duration(seconds: 60)), isTrue,
      reason: 'back in range, the stored audio syncs');
  final f = server.sent('/v1/audio/files').first;
  expect(int.parse(f.headers['x-omi-file-timestamp']!), greaterThan(0));
  final wall = int.parse(f.headers['x-omi-file-timestamp']!) + int.parse(f.headers['x-omi-clock-offset-ms']!);
  expect((wall - heard).abs(), lessThanOrEqualTo(2000),
      reason: 'stored audio lands at the wall time it was heard: device time plus the offset its clock had (two whole-second readings)');
  expect(await _poll(() async {
    final s = await omi.storage();
    return s['read_seq'] == s['write_seq'];
  }), isTrue, reason: 'deleted from the Omi once the server answered its hash');
  expect(server.sent('/v1/taps').length, taps, reason: 'a double-tap out of range writes no tap');
  expect((await omi.writes()).where((w) => '${w['note']}'.startsWith('haptic')).length, haptics);
}

/// n.firmware at the device seam: the release carries Plebian's build of the simulator's own
/// revision; the card offers it, and the update runs over the app's link against the
/// simulator's SMP server and MCUboot until the Omi restarts running it.
Future<void> firmwareUpdate(FakeServer server, OmiControl omi, AppModel m) async {
  final st = await omi.state();
  final version = st['firmware'] as String;
  // A build of its own each run: the simulator may already run an earlier run's.
  final (image, hash) = signedImage(version, [...List.generate(20000, (i) => i * 31 & 0xFF), ...'${DateTime.now().microsecondsSinceEpoch}'.codeUnits]);
  server
    ..firmware = MemSmp.meta(version, hash, image.length)
    ..firmwareImages[0] = image;
  expect(await _poll(() async => m.link.omiConnected), isTrue);
  await m.link.checkFirmware();
  expect(m.link.firmware?.version, version, reason: 'offered to the Omi it is built for');
  await m.link.installFirmware();
  expect(m.link.firmware, isNull, reason: 'installed: nothing left to offer');
  expect((await omi.state())['running'], MemSmp.hex(hash), reason: 'the Omi runs the package');
  final notes = [for (final w in await omi.writes()) if ('${w['char']}' == smpChar) '${w['note']}'];
  final all = notes.where((n) => n != 'smp fragment').toList();
  expect(all, contains('smp params'));
  final asked = all.sublist(all.lastIndexOf('smp params')); // this update's; the card's own checks list images first
  expect(asked[1], 'smp image list', reason: 'the update validates against the image list');
  expect(asked.where((n) => n.startsWith('smp upload')), isNotEmpty);
  expect(asked.skipWhile((n) => !n.startsWith('smp upload')).where((n) => !n.startsWith('smp upload')).take(3).toList(),
      ['smp storage erase', 'smp image confirm ${MemSmp.hex(hash)}', 'smp os reset'],
      reason: "the library's order after the upload: erase app settings, confirm, reset");
  expect((await omi.writes()).where((w) => w['char'] == smpChar && w['error'] != null), isEmpty, reason: 'every SMP write was a command of MTU - 3 or less');
}
