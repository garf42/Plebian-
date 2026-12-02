// n.app D22, D23 kill test: the Omi's battery dropping below Omi's own app's line (20%,
// omi@2fd0a9d app/lib/providers/device_provider.dart) raises one phone notification from
// the background link, with no screen built; levels below it after that raise none, and
// only a level above it lets the next drop notify again. Driven by the Omi simulator's
// battery level (tests/fixtures `fixture omi`, POST /control/battery), which it notifies
// to the subscribed phone as the Omi's battery service does.
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/device/transport.dart';
import 'package:plebian/link.dart';

import '../support/fake_server.dart';
import '../support/fakes.dart';

/// Why the simulator can't run here (null: it can). In CI it always runs: there a missing
/// FIXTURE_BIN fails the test instead of skipping it.
String? get simSkip =>
    (Platform.environment['FIXTURE_BIN'] ?? '').isNotEmpty || Platform.environment['CI'] == 'true' ? null : 'FIXTURE_BIN is not set';

/// A fresh Omi simulator on loopback: the process and its address.
Future<(Process, Uri)> simulator() async {
  final p = await Process.start(Platform.environment['FIXTURE_BIN']!, ['omi', '-addr', '127.0.0.1:0']);
  final line = await p.stdout.transform(utf8.decoder).transform(const LineSplitter()).first;
  return (p, Uri.parse('http://${(jsonDecode(line) as Map)['addr']}'));
}

Future<bool> until(bool Function() test, {Duration within = const Duration(seconds: 10)}) async {
  final end = DateTime.now().add(within);
  while (!test()) {
    if (DateTime.now().isAfter(end)) return false;
    await Future<void>.delayed(const Duration(milliseconds: 20));
  }
  return true;
}

/// The link on a fresh simulator, linked, telling [notifier].
Future<(Link, OmiControl, FakeApi)> linked(FakeNotifier notifier) async {
  HttpOverrides.global = null; // the simulator is real
  final (sim, base) = await simulator();
  addTearDown(sim.kill);
  final api = FakeApi();
  final link = Link(api: api, dir: Directory.systemTemp.createTempSync('plebian'), notifier: notifier);
  await link.attachOmi(SimTransport(base));
  addTearDown(link.close);
  expect(link.omiConnected, isTrue);
  return (link, OmiControl(base), api);
}

void main() {
  test('a drop below 20% notifies once; only a level above the line lets the next drop notify', () async {
    final notifier = FakeNotifier();
    final (_, omi, api) = await linked(notifier);
    // Each level the simulator sets, as the link takes it: its report of the Omi carries it.
    final told = <int, List<int>>{};
    for (final level in [25, 20, 19, 15, 19, 20, 19, 21, 18]) {
      final n = api.sent('/v1/omi/state').length;
      await omi.battery(level);
      expect(await until(() => api.sent('/v1/omi/state').skip(n).any((c) => (c.body as Map)['battery'] == level)), isTrue,
          reason: 'the link took $level%');
      told.putIfAbsent(level, () => [...notifier.batteries]); // as each level first came
    }
    expect(told[25], isEmpty, reason: 'above the line nothing is told');
    expect(told[20], isEmpty, reason: 'the line itself is not below it');
    expect(notifier.batteries, [19, 18], reason: 'once at the first level below 20%, again only after a level above it');
  }, skip: simSkip ?? false);

  test('the Omi at 12% raises a notification with no screen built', () async {
    final notifier = FakeNotifier();
    final (_, omi, _) = await linked(notifier);
    await omi.battery(12);
    expect(await until(() => notifier.batteries.isNotEmpty), isTrue, reason: 'the Omi at 12% raised a notification');
    expect(notifier.batteries, [12]);
  }, skip: simSkip ?? false);
}
