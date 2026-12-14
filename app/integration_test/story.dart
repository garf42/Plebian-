// The walking skeleton's story on the emulator, shared by the skeleton (the server at the
// host's loopback) and scenario A27 (the server on the test tailnet, reached through the
// app's own node): pair, the model connected, connect the Omi and talk, send a message,
// see the agent's reply drawn, and see a heard row land.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/main.dart';
import 'package:plebian/model.dart';
import 'package:plebian/node.dart';
import 'package:plebian/services.dart';
import 'package:plebian/strings.dart';
import 'package:plebian/ui/parts.dart';
import 'package:plebian/ui/shell.dart';

import '../test/support/fake_server.dart';
import '../test/support/fakes.dart';

Future<void> until(WidgetTester t, bool Function() test, {int seconds = 60}) async {
  for (var i = 0; i < seconds * 5 && !test(); i++) {
    await t.pump(const Duration(milliseconds: 200));
  }
}

/// The text field of the [Field] labelled [label].
Finder fieldText(String label) =>
    find.descendant(of: find.byWidgetPredicate((w) => w is Field && w.label == label), matching: find.byType(TextField));

/// The app booted as the emulator runs it: no enrolled fingerprint (pairing reads only the
/// device key's public half, and no admin action runs here), the Omi simulator at [sim].
Boot emulatorBoot(String sim, {Vault? vault, PhoneNode? node}) => Boot(
      vault: vault ?? MemoryVault(),
      signer: FakeSigner(),
      dir: () async => Directory.systemTemp.createTempSync('plebian'),
      notifier: FakeNotifier(),
      player: FakePlayer(),
      sim: Uri.parse(sim),
      service: () async {},
      node: node,
    );

/// What the story saw, for its caller to check: the skeleton with expect(), scenario A27's
/// app half with its stamped checks (seam_scenario.dart), so a step that did not happen is
/// a red of its own and the story runs on to the end.
class Told {
  AppModel? m;

  /// The Shell showed once pairing returned.
  bool paired = false;

  /// The commit the server reports.
  Object? commit;

  /// The agent replied in chat, and its message is drawn.
  bool replied = false, drawn = false;

  /// Heard rows on today's page.
  int heard = 0;
}

/// The story: [onPairPage] runs once the first-run Pair page shows, then the phone pairs
/// with the box at [addr] (host:port) with [code], and the rest follows as far as it gets.
Future<Told> story(
  WidgetTester t,
  Boot boot, {
  required String addr,
  required String code,
  required String sim,
  required String modelUrl,
  required String modelKey,
  Future<void> Function()? onPairPage,
}) async {
  final told = Told();
  await t.pumpWidget(PlebianApp(boot: boot, onOpen: (x) async => told.m = x));
  await until(t, () => find.bySemanticsLabel(S.code).evaluate().isNotEmpty);
  if (onPairPage != null) await onPairPage();
  await t.enterText(fieldText(S.code), 'plebian://pair?addr=$addr&code=$code');
  await t.tap(find.bySemanticsLabel(RegExp('^${S.pair} ')).first);
  await until(t, () => told.m != null);
  final m = told.m;
  told.paired = m != null && find.byType(Shell).evaluate().length == 1;
  if (m == null) return told;
  told.commit = (await m.api.get('/v1/version'))['commit'];
  // The model, connected and chosen as the Model card posts it.
  final listed = await m.api.send('POST', '/v1/setup/model', json: {'base_url': modelUrl, 'api_key': modelKey});
  final first = ((listed['models'] as List).first as Map)['id'];
  await m.api.send('POST', '/v1/setup/model/select', json: {'provider_id': listed['provider_id'], 'model': first, 'role': 'main'});

  await until(t, () => m.link.omiConnected, seconds: 30);
  final omi = OmiControl(Uri.parse(sim));
  final talk = await omi.talk([
    {'speaker': 'a', 'text': 'the gravel comes on wednesday', 'pause_ms': 400},
    {'speaker': 'b', 'text': 'down by the culvert, not the top of the drive', 'pause_ms': 0},
  ]) as Map;
  await t.pump(Duration(milliseconds: (talk['duration_ms'] as num).toInt() + 1000));
  // The simulator sends frames only while it talks: the stretch ends when the link
  // drops and the next one opens a new stream.
  await omi.range(false);
  await until(t, () => !m.link.omiConnected, seconds: 30);
  await omi.range(true);
  await until(t, () => m.link.omiConnected, seconds: 30);

  await t.enterText(find.byType(TextField).last, 'what did dale say about the gravel');
  await t.tap(find.bySemanticsLabel(S.send));
  // The loop takes a message once the owner's usual pause has passed (a minute at first).
  await until(t, () => m.thread.any((e) => e['type'] == 'message' && e['from'] == 'agent'), seconds: 150);
  told.replied = m.thread.any((e) => e['type'] == 'message' && e['from'] == 'agent');
  await t.pump();
  told.drawn = find.byWidgetPredicate((w) => w is Message && !w.mine).evaluate().isNotEmpty;

  final page = '/v1/days/${(await m.api.get('/v1/today'))['date']}';
  for (var i = 0; i < 90 && told.heard == 0; i++) {
    told.heard = ((await m.api.get(page))['heard'] as List).length;
    if (told.heard == 0) await t.pump(const Duration(seconds: 1));
  }
  return told;
}
