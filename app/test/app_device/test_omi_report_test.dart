// n.app D19 kill test: the app's report of the Omi (POST /v1/omi/state), which the server
// keeps as the Omi's live state for the agent's omi skill, carries what the Omi says of
// itself at the link: its model and firmware revision, its battery, and the link's state.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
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
}
