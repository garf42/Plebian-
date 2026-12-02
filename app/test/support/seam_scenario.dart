// The app's halves of A05 and A06 at the device seam, against the Omi simulator
// (tests/fixtures/omi) and the server under test (tests/seams/serve.sh). The app runs its
// own code from pairing down: Link, OmiDevice, the protocol, SimTransport; what it did is
// read back from the server's own projections (GET /v1/taps, the day page's heard rows).
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/api.dart';
import 'package:plebian/device/smp.dart';
import 'package:plebian/main.dart';
import 'package:plebian/model.dart';
import 'package:plebian/services.dart';

import 'fake_server.dart';
import 'fakes.dart';

/// An app paired with the server at [base] by [code], as the Pair screen pairs, whose Omi
/// is the simulator at [omi].
Future<Boot> seamBoot(Uri base, String code, Uri omi) async {
  final vault = MemoryVault(), signer = FakeSigner();
  await pair(vault, signer, base, code);
  vault.m['omi'] = 'sim';
  return Boot(
    vault: vault,
    signer: signer,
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

/// The taps the server holds, newest first.
Future<List<Json>> _taps(AppModel m) async => ((await m.api.get('/v1/taps') as Json)['taps'] as List).cast<Json>();

/// Today's talk rows on the server.
Future<List<Json>> _talk(AppModel m) async {
  final date = (await m.api.get('/v1/today') as Json)['date'];
  return [for (final r in ((await m.api.get('/v1/days/$date') as Json)['heard'] as List).cast<Json>()) if (r['source'] == 'talk') r];
}

Future<void> a05DoubleTap(AppModel m, OmiControl omi) async {
  final before = (await _taps(m)).length;
  expect(await _poll(() async => ((await omi.state())['subscribed'] as List? ?? const []).contains('23ba7925-0000-1000-7450-346eac492e92')), isTrue,
      reason: 'the app subscribes to the button');
  expect(await omi.doubleTap(), {'heard': true});
  expect(await _poll(() async => (await _taps(m)).length > before), isTrue, reason: 'a double-tap writes a tap on the server');
  final taps = await _taps(m);
  expect(taps.length, before + 1);
  expect(taps.first['how'], 'omi');
  expect(await _poll(() async => (await omi.writes()).any((w) => w['note'] == 'haptic 100 ms')), isTrue, reason: 'and buzzes 100 ms');
}

Future<void> a06OutOfRange(AppModel m, OmiControl omi) async {
  final taps = (await _taps(m)).length;
  final haptics = (await omi.writes()).where((w) => '${w['note']}'.startsWith('haptic')).length;
  await omi.range(false);
  expect(await _poll(() async => !m.link.omiConnected), isTrue);
  expect(await omi.doubleTap(), {'heard': false});
  // Out of range the Omi's clock runs 37 minutes ahead of the phone's (A06's server half takes the same skew).
  await omi.clock(DateTime.now().add(const Duration(minutes: 37)).millisecondsSinceEpoch);
  final heard = DateTime.now();
  final talk = await omi.talk([
    {'speaker': 'a', 'text': 'the twenty foot culvert pipe is three forty', 'pause_ms': 0},
  ]) as Map;
  await Future<void>.delayed(Duration(milliseconds: (talk['duration_ms'] as num).toInt() + 500));
  final stored = await omi.storage();
  expect((stored['write_seq'] as num) > (stored['read_seq'] as num), isTrue, reason: 'out of range, the Omi records to storage');
  await omi.range(true);
  // The file's wall time is its device time plus the offset its clock had, two whole-second
  // readings (within 2 s of `heard`), and its speech starts within its first two seconds
  // (A06's server half, true_wall_time).
  bool near(Json r) {
    final d = DateTime.parse(r['at'] as String).difference(heard).inMilliseconds;
    return d >= -2000 && d < 4000;
  }

  // As long as the skeleton gives a heard row to land.
  expect(await _poll(() async => (await _talk(m)).any(near), within: const Duration(seconds: 90)), isTrue,
      reason: 'back in range, the stored audio syncs and lands as a heard row at the wall time it was heard');
  expect(await _poll(() async {
    final s = await omi.storage();
    return s['read_seq'] == s['write_seq'];
  }), isTrue, reason: 'deleted from the Omi once the server answered its hash');
  expect((await _taps(m)).length, taps, reason: 'a double-tap out of range writes no tap');
  expect((await omi.writes()).where((w) => '${w['note']}'.startsWith('haptic')).length, haptics);
}

/// n.firmware at the device seam: the server under test carries the release's package built
/// for the simulator's own model and revision (fixture firmware, laid by serve.sh); the card
/// offers it, and the update runs over the app's link against the simulator's SMP server and
/// MCUboot until the Omi restarts running it.
Future<void> firmwareUpdate(AppModel m, OmiControl omi) async {
  final package = await m.api.get('/v1/firmware') as Json;
  final hash = ((package['images'] as List).single as Json)['hash'] as String;
  expect((await omi.state())['firmware'], package['firmware'], reason: 'the package is built for the revision the Omi runs');
  expect(await _poll(() async => m.link.omiConnected), isTrue);
  await m.link.checkFirmware();
  expect(m.link.firmware?.version, package['firmware'], reason: 'offered to the Omi it is built for');
  await m.link.installFirmware();
  expect(m.link.firmware, isNull, reason: 'installed: nothing left to offer');
  expect((await omi.state())['running'], hash, reason: 'the Omi runs the package');
  final notes = [for (final w in await omi.writes()) if ('${w['char']}' == smpChar) '${w['note']}'];
  final all = notes.where((n) => n != 'smp fragment').toList();
  expect(all, contains('smp params'));
  final asked = all.sublist(all.lastIndexOf('smp params')); // this update's; the card's own checks list images first
  expect(asked[1], 'smp image list', reason: 'the update validates against the image list');
  // The package's image is Omi's own release size (fixture firmware): its upload is the hundred
  // and more requests a real update makes, each taken at the offset the Omi holds.
  final taken = [for (final n in asked) if (RegExp(r'^smp upload off \d+ len (\d+)$').firstMatch(n) case final u?) int.parse(u[1]!)];
  expect(taken.fold<int>(0, (a, b) => a + b), ((package['images'] as List).single as Json)['size'], reason: 'the whole image went up');
  expect(asked.skipWhile((n) => !n.startsWith('smp upload')).where((n) => !n.startsWith('smp upload')).take(3).toList(),
      ['smp storage erase', 'smp image confirm $hash', 'smp os reset'],
      reason: "the library's order after the upload: erase app settings, confirm, reset");
  expect((await omi.writes()).where((w) => w['char'] == smpChar && w['error'] != null), isEmpty, reason: 'every SMP write was a command of MTU - 3 or less');
}
