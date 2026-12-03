// n.app_device D7 kill test: the Omi link comes back by itself, set up as a
// new link (MTU, subscriptions, time sync) — after a drop once the Omi is back
// in range, and when the first connect fails because the Omi is out of range
// as the app starts.
import 'dart:async';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/device/omi_protocol.dart';
import 'package:plebian/link.dart';

import '../support/fakes.dart';
import '../support/mem_transport.dart';

Link newLink(FakeApi api) => Link(api: api, dir: Directory.systemTemp.createTempSync('plebian'), notifier: FakeNotifier());

Future<bool> until(bool Function() test) async {
  for (var i = 0; i < 100 && !test(); i++) {
    await Future<void>.delayed(const Duration(milliseconds: 50));
  }
  return test();
}

void main() {
  test('a drop and a return: subscriptions and the time sync again, and a double-tap after it makes a tap', () async {
    final api = FakeApi();
    final link = newLink(api);
    final t = MemTransport(firmware: '3.0.20')..onStorage = (_) {};
    await link.attachOmi(t);
    addTearDown(link.close);
    expect(link.omiConnected, isTrue);

    t.setConnected(false);
    expect(await until(() => !link.omiConnected), isTrue);
    t.subscribed.clear();
    final syncs = t.writesTo(timeWrite).length;
    t.setConnected(true);
    expect(await until(() => link.omiConnected), isTrue);
    expect(t.subscribed, containsAll([audioData, buttonTrigger]));
    expect(t.writesTo(timeWrite), hasLength(syncs + 1));

    t.notify(buttonTrigger, [buttonDouble, 0, 0, 0, 0, 0, 0, 0]);
    expect(await until(() => api.sent('/v1/taps').length == 1), isTrue);
    expect(t.writesTo(hapticWrite), [
      [hapticShort],
    ]);
  });

  test('a first connect that fails (out of range at start) is asked again until the Omi links', () async {
    final api = FakeApi();
    final link = newLink(api);
    final t = MemTransport(firmware: '3.0.20')
      ..onStorage = (_) {}
      ..refuse = 1;
    await link.attachOmi(t);
    addTearDown(link.close);
    expect(link.omiConnected, isFalse);
    expect(await until(() => link.omiConnected), isTrue);
    expect(t.connects, 2);
    expect(t.subscribed, contains(audioData));
  });

  test('pairing another Omi replaces the one held: one tap per double-tap', () async {
    final api = FakeApi();
    final link = newLink(api);
    final first = MemTransport(firmware: '3.0.20')..onStorage = (_) {};
    final second = MemTransport(firmware: '3.0.20')..onStorage = (_) {};
    await link.attachOmi(first);
    await link.attachOmi(second);
    addTearDown(link.close);
    first.notify(buttonTrigger, [buttonDouble, 0, 0, 0, 0, 0, 0, 0]);
    second.notify(buttonTrigger, [buttonDouble, 0, 0, 0, 0, 0, 0, 0]);
    expect(await until(() => api.sent('/v1/taps').isNotEmpty), isTrue);
    await Future<void>.delayed(const Duration(milliseconds: 100));
    expect(api.sent('/v1/taps'), hasLength(1));
  });

  test('a double-tap while the link is still being set up (the button already subscribed) makes a tap', () async {
    final api = FakeApi();
    final link = newLink(api);
    final hold = Completer<void>();
    final t = MemTransport(firmware: '3.0.20')
      ..onStorage = (_) {}
      ..beforeRead = (c) => c == timeRead ? hold.future : Future<void>.value();
    final attached = link.attachOmi(t);
    addTearDown(link.close);
    expect(await until(() => t.subscribed.contains(buttonTrigger)), isTrue);
    expect(link.omiConnected, isFalse);
    t.notify(buttonTrigger, [buttonDouble, 0, 0, 0, 0, 0, 0, 0]);
    expect(await until(() => api.sent('/v1/taps').length == 1), isTrue, reason: 'the tap is posted before the time sync ends');
    hold.complete();
    await attached;
    expect(link.omiConnected, isTrue);
  });
}
