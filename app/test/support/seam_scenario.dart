// The app's halves of A05 and A06 at the device seam, against the Omi simulator
// (tests/fixtures/omi) and the server under test (tests/seams/serve.sh). The app runs its
// own code from pairing down: Link, OmiDevice, the protocol, SimTransport; what it did is
// read back from the server's own projections (GET /v1/taps, the day page's heard rows).
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/api.dart';
import 'package:plebian/device/smp.dart';
import 'package:plebian/main.dart';
import 'package:plebian/model.dart';
import 'package:plebian/services.dart';

import 'fake_server.dart';
import 'fakes.dart';
import 'seam_stamps.dart';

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

/// The A05/A06 app halves' assertions. Each prints a RESULT line as the acceptance harness's
/// c.Check does (scenario, assertion, pass, stamp, why), stamped from seam_stamps.dart
/// (tests/acceptance/first_red.py dart writes it), so first_red.py records the first run that
/// saw it red and build/scripts/check.py fails while one has none. A red is kept, not thrown,
/// so one run shows every red; [verify] fails the test on any. A check with no stamp in
/// seam_stamps.dart (one first_red.py cannot see, or one added without `first_red.py dart`)
/// fails too, so no check runs unrecorded (n.proof D33).
class SeamChecks {
  final failed = <String>[];

  bool call(String scenario, String id, bool ok, String why) {
    final stamp = seamStamps['$scenario $id'];
    final line = <String, Object>{'scenario': scenario, 'assertion': id, 'pass': ok, 'stamp': stamp ?? ''};
    if (stamp == null) {
      failed.add('$scenario $id: no stamp in seam_stamps.dart (python3 -I tests/acceptance/first_red.py dart writes it)');
    }
    if (!ok) {
      line['why'] = why;
      failed.add('$scenario $id: $why');
    }
    print('RESULT ${jsonEncode(line)}'); // ignore: avoid_print (the line is the record first_red.py reads)
    return ok;
  }

  void verify() => expect(failed, isEmpty, reason: 'the A05/A06 app halves');
}

/// The Omi's button characteristic (omi_protocol.dart).
const _button = '23ba7925-0000-1000-7450-346eac492e92';

bool _haptic(dynamic w) => '${(w as Map)['note']}'.startsWith('haptic');

Future<void> a05DoubleTap(AppModel m, OmiControl omi, SeamChecks check) async {
  final before = (await _taps(m)).length;
  check('A05', 'app_subscribes_button', await _poll(() async => ((await omi.state())['subscribed'] as List? ?? const []).contains(_button)),
      'the app never subscribed to the button');
  final tap = await omi.doubleTap() as Map;
  check('A05', 'app_tap_heard', tap['heard'] == true, 'the Omi simulator answered the double-tap with $tap');
  check('A05', 'app_tap_written', await _poll(() async => (await _taps(m)).length > before), 'a double-tap wrote no tap on the server');
  final taps = await _taps(m);
  final how = taps.isEmpty ? null : taps.first['how'];
  check('A05', 'app_one_tap', taps.length == before + 1, '${taps.length - before} taps written for one double-tap');
  check('A05', 'app_tap_from_omi', how == 'omi', 'the newest tap came by $how');
  check('A05', 'app_buzzes_100ms', await _poll(() async => (await omi.writes()).any((w) => (w as Map)['note'] == 'haptic 100 ms')),
      'no 100 ms haptic written to the Omi');
}

/// Each A06 prohibition holds only with the positive it presupposes (n.proof D35): the app
/// held the Omi in range (A05 left it linked) and then saw it go; the Omi stored a file that
/// was then read.
Future<void> a06OutOfRange(AppModel m, OmiControl omi, SeamChecks check) async {
  final taps = (await _taps(m)).length;
  final haptics = (await omi.writes()).where(_haptic).length;
  final linked = m.link.omiConnected;
  await omi.range(false);
  final unlinked = await _poll(() async => !m.link.omiConnected);
  check('A06', 'app_unlinked_out_of_range', linked && unlinked,
      linked ? 'the app still holds the Omi out of range' : 'the app never held the Omi in range');
  final gone = linked && unlinked;
  final tap = await omi.doubleTap() as Map;
  check('A06', 'app_tap_unheard_out_of_range', gone && tap['heard'] == false,
      'out of range (the app held the Omi and lost it: $gone), the Omi simulator answered the double-tap with $tap');
  // Out of range the Omi's clock runs 37 minutes ahead of the phone's (A06's server half takes the same skew).
  await omi.clock(DateTime.now().add(const Duration(minutes: 37)).millisecondsSinceEpoch);
  final heard = DateTime.now();
  final talk = await omi.talk([
    {'speaker': 'a', 'text': 'the twenty foot culvert pipe is three forty', 'pause_ms': 0},
  ]) as Map;
  await Future<void>.delayed(Duration(milliseconds: (talk['duration_ms'] as num).toInt() + 500));
  final stored = await omi.storage();
  final kept = (stored['write_seq'] as num) > (stored['read_seq'] as num);
  check('A06', 'app_omi_records_to_storage', gone && kept, 'out of range (the app held the Omi and lost it: $gone), the Omi stored: $stored');
  await omi.range(true);
  // The file's wall time is its device time plus the offset its clock had, two whole-second
  // readings (within 2 s of `heard`), and its speech starts within its first two seconds
  // (A06's server half, true_wall_time).
  bool near(Json r) {
    final d = DateTime.parse(r['at'] as String).difference(heard).inMilliseconds;
    return d >= -2000 && d < 4000;
  }

  check('A06', 'app_stored_audio_lands', await _poll(() async => (await _talk(m)).any(near), within: const Duration(seconds: 90)),
      'back in range, the stored audio did not land as a heard row at the wall time it was heard');
  check('A06', 'app_stored_file_deleted', kept && await _poll(() async {
    final s = await omi.storage();
    return (s['read_seq'] as num) >= (stored['write_seq'] as num) && s['read_seq'] == s['write_seq'];
  }), kept ? 'the Omi kept the stored file after the server answered its hash' : 'the Omi stored no file to delete: $stored');
  final after = (await _taps(m)).length;
  check('A06', 'app_no_tap_out_of_range', gone && after == taps,
      '${after - taps} taps written for a double-tap out of range (the app held the Omi and lost it: $gone)');
  final buzzed = (await omi.writes()).where(_haptic).length;
  check('A06', 'app_no_buzz_out_of_range', gone && buzzed == haptics,
      '${buzzed - haptics} haptics written for a double-tap out of range (the app held the Omi and lost it: $gone)');
}

/// The Omi out of range and back, so the app sets up a new link and reads the Omi afresh.
Future<void> _relink(AppModel m, OmiControl omi) async {
  await omi.range(false);
  expect(await _poll(() async => !m.link.omiConnected), isTrue, reason: 'the link dropped');
  await omi.range(true);
  expect(await _poll(() async => m.link.omiConnected), isTrue, reason: 'the link is back');
}

/// n.firmware at the device seam: the server under test carries the release's package built
/// for the simulator's own model and revision (fixture firmware, laid by serve.sh) and its
/// tag's approved bootloaders, the simulator's own among them; the card offers it, refuses it
/// on a loader the package does not name and on an unreadable identity, and the update runs
/// over the app's link against the simulator's SMP server and MCUboot until the Omi restarts
/// running it.
Future<void> firmwareUpdate(AppModel m, OmiControl omi) async {
  expect(await _poll(() async => m.link.omiConnected), isTrue);
  final approved = m.link.omi!.bootloader;
  expect(approved, isNotNull, reason: "the simulator serves its tag's release loader, measured");
  final package = await m.api.get('/v1/firmware', {'bootloader': approved!}) as Json;
  final hash = ((package['images'] as List).single as Json)['hash'] as String;
  expect(package['bootloaders'], contains(approved));
  expect((await omi.state())['firmware'], package['firmware'], reason: 'the package is built for the revision the Omi runs');
  await m.link.checkFirmware();
  expect(m.link.firmware?.version, package['firmware'], reason: 'offered to the Omi it is built for');

  // The refusal through the server and the simulator: a measured loader the package does not
  // name (the server answers it no package), then an identity the Omi could not read.
  final unapproved = 'ab' * 32;
  await expectLater(m.api.get('/v1/firmware', {'bootloader': unapproved}), throwsA(isA<ApiError>().having((e) => e.status, 'status', 404)));
  for (final (status, sha) in [(1, unapproved), (2, null)]) {
    await omi.boot(status, sha);
    await _relink(m, omi);
    expect(m.link.omi!.bootloader, sha, reason: 'the link read the identity afresh');
    await m.link.checkFirmware();
    expect(m.link.firmware, isNull, reason: 'no offer on bootloader status $status $sha');
  }
  await omi.boot(1, approved);
  await _relink(m, omi);
  await m.link.checkFirmware();
  expect(m.link.firmware?.version, package['firmware'], reason: 'offered again on the approved loader');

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
