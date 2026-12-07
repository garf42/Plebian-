// n.app D22, D23 kill test: the Omi's battery dropping below Omi's own app's line (20%,
// omi@2fd0a9d app/lib/providers/device_provider.dart) raises one phone notification from
// the background link, with no screen built; levels below it after that raise none, and
// only a level above it lets the next drop notify again; an Omi attached in another's place
// has its own drop. Driven by the Omi simulator's battery level (tests/fixtures `fixture
// omi`, POST /control/battery), which it notifies to the subscribed phone as the Omi's
// battery service does. The notification reads a label and the level, and tapping it opens
// the Omi page.
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/device/omi_protocol.dart';
import 'package:plebian/device/transport.dart';
import 'package:plebian/link.dart';
import 'package:plebian/model.dart';
import 'package:plebian/services.dart';
import 'package:plebian/ui/admin.dart';
import 'package:plebian/ui/common.dart';
import 'package:plebian/ui/shell.dart';

import '../support/fake_server.dart';
import '../support/fakes.dart';
import '../support/mem_transport.dart';

/// Why the simulator can't run here (null: it can). In CI it always runs: there a missing
/// FIXTURE_BIN fails the test instead of skipping it.
String? get simSkip =>
    (Platform.environment['FIXTURE_BIN'] ?? '').isNotEmpty || Platform.environment['CI'] == 'true' ? null : 'FIXTURE_BIN is not set';

/// A fresh Omi simulator on loopback, its battery at [battery]%: the process and its address.
Future<(Process, Uri)> simulator({int battery = 100}) async {
  final p = await Process.start(Platform.environment['FIXTURE_BIN']!, ['omi', '-addr', '127.0.0.1:0', '-battery', '$battery']);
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

  test('an Omi attached in place of one that told its drop tells its own', () async {
    final notifier = FakeNotifier();
    final (link, first, api) = await linked(notifier);
    await first.battery(12);
    expect(await until(() => notifier.batteries.isNotEmpty), isTrue);
    // The second Omi is below the line from the start: no level above it ever comes.
    final (sim, base) = await simulator(battery: 15);
    addTearDown(sim.kill);
    await link.attachOmi(SimTransport(base));
    expect(link.omiConnected, isTrue);
    final n = api.sent('/v1/omi/state').length;
    await OmiControl(base).battery(14);
    expect(await until(() => api.sent('/v1/omi/state').skip(n).any((c) => (c.body as Map)['battery'] == 14)), isTrue,
        reason: 'the link took 14% from the second Omi');
    expect(notifier.batteries, [12, 14], reason: "the second Omi's drop is its own");
  }, skip: simSkip ?? false);

  // n.app D33 kill test: on the dock the level the Omi sends is the firmware's held one
  // (omi@2fd0a9d battery.c battery_soc_policy), so a level below the line while charging tells
  // nothing; off the dock the next drop is told.
  test('a level the Omi sends while charging tells nothing', () async {
    final notifier = FakeNotifier();
    final link = Link(api: FakeApi(), dir: Directory.systemTemp.createTempSync('plebian'), notifier: notifier);
    final t = MemTransport(battery: 66)
      ..charging = 1
      ..onStorage = (_) {};
    await link.attachOmi(t);
    addTearDown(link.close);
    t.notify(batteryLevel, [12]);
    await pumpEventQueue();
    expect(notifier.batteries, isEmpty, reason: '12% on the dock is not the charge');
    t
      ..notify(chargingStatus, [0])
      ..notify(batteryLevel, [12]);
    await pumpEventQueue();
    expect(notifier.batteries, [12], reason: 'off the dock 12% is');
  });

  test('the notification reads a label and the level', () {
    expect(PhoneNotifier.batteryText(19), ('Omi', 'Battery 19%'));
  });

  testWidgets('tapping the notification opens the Omi page', (t) async {
    phone(t);
    final m = await model(FakeApi());
    await t.pumpWidget(host(m, const Shell(), tuned: still));
    await t.pumpAndSettle();
    m.opened(PhoneNotifier.omi);
    await t.pumpAndSettle();
    final omiPage = find.ancestor(of: find.byType(OmiPane, skipOffstage: false), matching: find.byType(Shown, skipOffstage: false));
    expect(t.widget<Shown>(omiPage.first).on, isTrue, reason: 'the Omi page is on view');
    m.opened('1');
    await t.pumpAndSettle();
    expect(m.tab, AppModel.chatPage, reason: "a message's notification still opens chat");
  });
}
