// n.app D19, D34, D35, D36, D37, D38 and n.app_device D10 kill tests: the app's report of the Omi (POST
// /v1/omi/state), which the server keeps as the Omi's live state for the agent's omi skill,
// carries what the Omi says of itself at the link: its model and firmware revision, its
// battery, its charging status, and the link's state; the server's answer, the state it keeps,
// is the app's Omi state.
import 'dart:async';
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/device/omi_protocol.dart';
import 'package:plebian/link.dart';

import '../support/fakes.dart';
import '../support/mem_transport.dart';

void main() {
  test('the report of a linked Omi names its model and firmware revision', () async {
    final api = FakeApi();
    final link = Link(api: api, dir: Directory.systemTemp.createTempSync('plebian'), notifier: FakeNotifier());
    final t = MemTransport(firmware: '3.0.24', model: 'Omi CV 1', battery: 41)..onStorage = (_) {};
    await link.attachOmi(t);
    addTearDown(link.close);
    expect(link.omiConnected, isTrue);
    final linked = [for (final c in api.sent('/v1/omi/state')) c.body as Map].where((b) => b['connected'] == true).toList();
    expect(linked, isNotEmpty);
    expect(linked.last, containsPair('model', 'Omi CV 1'));
    expect(linked.last, containsPair('firmware', '3.0.24'));
    expect(linked.last, containsPair('battery', 41));
  });

  test("the report carries the Omi's charging status, read at the link and sent again at each change", () async {
    final api = FakeApi();
    final link = Link(api: api, dir: Directory.systemTemp.createTempSync('plebian'), notifier: FakeNotifier());
    final t = MemTransport(battery: 66)
      ..charging = 1
      ..onStorage = (_) {};
    await link.attachOmi(t);
    addTearDown(link.close);
    Map last() => api.sent('/v1/omi/state').last.body as Map;
    expect([for (final c in api.sent('/v1/omi/state')) (c.body as Map)['connected']], everyElement(isTrue),
        reason: 'the status the Omi notifies on the subscribe, inside the setup, reports no Omi out of range');
    expect(last(), allOf(containsPair('connected', true), containsPair('charging', true)), reason: 'read at the link');
    expect(t.subscribed, contains(chargingStatus), reason: 'the Omi notifies a change only to a phone subscribed to it');
    t.notify(chargingStatus, [0]);
    await pumpEventQueue();
    expect(last(), containsPair('charging', false), reason: 'a change the Omi notifies is reported');
    t.setConnected(false);
    await pumpEventQueue();
    expect(last(), allOf(containsPair('connected', false), containsPair('charging', null)), reason: 'an Omi out of range: no charging status known');
  });

  test('the charging status is read at the link, not waited for (as Omi\'s app reads it before it listens)', () async {
    final api = FakeApi();
    final link = Link(api: api, dir: Directory.systemTemp.createTempSync('plebian'), notifier: FakeNotifier());
    final t = MemTransport()
      ..charging = 1
      ..chargingOnSubscribe = false
      ..onStorage = (_) {};
    await link.attachOmi(t);
    addTearDown(link.close);
    expect(api.sent('/v1/omi/state').last.body, allOf(containsPair('connected', true), containsPair('charging', true)));
  });

  test('a firmware without the charging status reports none', () async {
    final api = FakeApi();
    final link = Link(api: api, dir: Directory.systemTemp.createTempSync('plebian'), notifier: FakeNotifier());
    await link.attachOmi(MemTransport()..onStorage = (_) {});
    addTearDown(link.close);
    expect(link.omiConnected, isTrue);
    expect(api.sent('/v1/omi/state').last.body, allOf(containsPair('connected', true), containsPair('charging', null)));
  });

  test("the server's answer to the report is the app's Omi state, with no omi event (an app started with nothing changed)", () async {
    final m = await model(FakeApi());
    await m.link.attachOmi(MemTransport(battery: 41)..onStorage = (_) {});
    addTearDown(m.link.close);
    await pumpEventQueue();
    expect(m.omiState, isNotNull, reason: "the server's answer is the Omi's state");
    expect(m.omiState, allOf(containsPair('type', 'omi'), containsPair('state', 'live'), containsPair('battery', 41)));
  });

  test("an answer that changes nothing but the kept time redraws nothing (one every 5 s while linked)", () async {
    final m = await model(FakeApi());
    final t = MemTransport(battery: 41)..onStorage = (_) {};
    await m.link.attachOmi(t);
    addTearDown(m.link.close);
    await pumpEventQueue();
    final rev = m.revision;
    t.notify(batteryLevel, [41]);
    await pumpEventQueue();
    expect(m.revision, rev, reason: 'the same level again changes nothing drawn');
    t.notify(batteryLevel, [40]);
    await pumpEventQueue();
    expect(m.revision, greaterThan(rev), reason: 'a level that moved is drawn');
    expect(m.omiState, containsPair('battery', 40));
  });

  test('a report asked for while one is in flight goes once that one is answered (the last answer is the last state)', () async {
    final api = _Held();
    final m = await model(api);
    final t = MemTransport(battery: 41)..onStorage = (_) {};
    await m.link.attachOmi(t);
    addTearDown(m.link.close);
    await pumpEventQueue();
    final held = api.hold = Completer<void>();
    t.notify(batteryLevel, [40]); // a live report, its answer held on the way back
    await pumpEventQueue();
    t.setConnected(false); // the link drops while it is in flight
    await pumpEventQueue();
    held.complete();
    await pumpEventQueue();
    expect((api.sent('/v1/omi/state').last.body as Map)['connected'], isFalse, reason: 'the Omi out of range is the last report');
    expect(m.omiState, containsPair('state', 'out_of_range'), reason: 'a live answer that came back late is not the Omi\'s state');
  });
}

/// A server whose answer to the next Omi report waits for [hold]; reports after it are
/// answered at once.
class _Held extends FakeApi {
  Completer<void>? hold;

  @override
  Future<dynamic> send(String method, String path, {Object? json, Uint8List? raw, Map<String, String> headers = const {}}) async {
    final h = path == '/v1/omi/state' ? hold : null;
    final answer = await super.send(method, path, json: json, raw: raw, headers: headers);
    if (h != null) {
      hold = null;
      await h.future;
    }
    return answer;
  }
}
