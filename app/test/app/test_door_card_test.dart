// n.app D51, D52 kill test: Settings → Claude (PL-10, conventions: the Claude card, G294).
// Its circles sign the door's act with the device key, the act named in the signed body;
// the token the open answers is drawn once, copied only on the owner's tap, and kept
// nowhere: not in the vault, the outbox, the thread or a file, not after the card is left,
// and never read from the server.
import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/model.dart';
import 'package:plebian/services.dart';
import 'package:plebian/strings.dart';
import 'package:plebian/ui/admin.dart';
import 'package:plebian/ui/common.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/shell.dart';

import '../support/fakes.dart';
import '../support/fixtures.dart';
import '../support/screens.dart';

Finder circle(String label) => find.byWidgetPredicate((w) => w is Act && w.label == label);
final connect = circle('${S.connect}: ${S.claude}'), revoke = circle('${S.revoke}: ${S.claude}');
final copyUrl = circle('${S.copy}: ${S.url}'), copyToken = circle('${S.copy}: ${S.token.toLowerCase()}');

Future<void> press(WidgetTester t, Finder f) async {
  t.widget<Act>(f).onTap();
  await t.pumpAndSettle();
}

/// Settings with the Claude card open over [door].
Future<(FakeApi, AppModel)> card(WidgetTester t, Map<String, Object?> door) async {
  phone(t);
  final api = FakeApi();
  final m = await model(api);
  claude(m, door);
  await t.pumpWidget(host(m, const Shell(), tuned: still));
  await t.pumpAndSettle();
  return (api, m);
}

void main() {
  final copied = <String?>[];
  setUp(() {
    copied.clear();
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(SystemChannels.platform, (c) async {
      if (c.method == 'Clipboard.setData') copied.add((c.arguments as Map)['text'] as String?);
      return null;
    });
  });

  testWidgets('open and close are signed with the device key, the act named in the signed body', (t) async {
    final (api, m) = await card(t, {'status': 'not connected'});
    expect(revoke, findsNothing, reason: 'no door to revoke');
    await press(t, connect);
    if (revoke.evaluate().isNotEmpty) await press(t, revoke);
    final calls = [for (final c in api.calls) if (c.path.startsWith('/v1/admin/door')) c];
    expect([for (final c in calls) '${c.method} ${c.path}'], ['POST /v1/admin/door', 'POST /v1/admin/door']);
    for (final (c, act) in [(calls[0], 'open'), (calls[1], 'close')]) {
      expect(c.body, isA<Uint8List>(), reason: 'the bytes signed are the bytes sent');
      final body = jsonDecode(utf8.decode(c.body! as Uint8List)) as Map;
      expect(body.keys.toSet(), {'door', 'nonce', 'at'});
      expect(body['door'], act);
      expect(c.headers['X-Plebian-Signature'], isNotEmpty);
      expect((m.signer as FakeSigner).signedBodies, contains(c.body), reason: '$act is signed by the device key');
    }
    expect(connect, findsOneWidget, reason: 'revoked, the card offers to connect again');
  });

  testWidgets("the door's token is shown once and kept nowhere", (t) async {
    final (api, m) = await card(t, {'status': 'not connected'});
    final token = find.text(doorToken);
    await press(t, connect);
    expect(token, findsOneWidget, reason: 'the answer draws the token');
    expect(find.text(doorUrl), findsOneWidget);
    expect(copied, isEmpty, reason: 'nothing is copied but on the owner\'s tap');
    await press(t, copyToken);
    await press(t, copyUrl);
    expect(copied, [doorToken, doorUrl]);

    final kept = [
      ...(m.vault as MemoryVault).m.values,
      jsonEncode(m.link.outbox.items),
      jsonEncode(m.link.outbox.refused),
      jsonEncode(m.thread),
      for (final f in m.link.dir.listSync(recursive: true).whereType<File>()) f.readAsStringSync(),
    ];
    expect(kept.where((k) => k.contains(doorToken)), isEmpty, reason: 'the token is kept nowhere');

    // The card left (closed), the page left and the app back: the token is not drawn again.
    m.toggleSection('claude');
    await t.pumpAndSettle();
    m.toggleSection('claude');
    await t.pumpAndSettle();
    expect(token, findsNothing, reason: 'closed and opened again, the card shows no token');
    expect(find.text(doorUrl), findsOneWidget, reason: 'the URL stays while the door is open');
    await press(t, revoke);
    await press(t, connect);
    expect(token, findsOneWidget);
    m.setTab(AppModel.chatPage);
    await t.pumpAndSettle();
    m.setTab(AppModel.settingsPage);
    await t.pumpAndSettle();
    expect(token, findsNothing, reason: 'Settings left and come back to, the card shows no token');
    await press(t, revoke);
    await press(t, connect);
    expect(token, findsOneWidget);
    unawaited(push(t.element(revoke), const ArchivePage()));
    await t.pumpAndSettle();
    Navigator.of(t.element(find.byType(ArchivePage))).pop();
    await t.pumpAndSettle();
    expect(token, findsNothing, reason: 'a page pushed over Settings and popped, the card shows no token');

    // A server that sent a token on its card would not have it drawn.
    setDoor(api, {'status': 'connected', 'url': doorUrl, 'token': 'zZleakedTokenFromTheCard'});
    m.refresh();
    await t.pumpAndSettle();
    expect(find.text('zZleakedTokenFromTheCard'), findsNothing, reason: 'the token is never read from the server');
  });

  testWidgets('the card draws its status and the circles its state allows', (t) async {
    for (final (door, word, open) in [
      (<String, Object?>{'status': 'not connected'}, 'not connected', false),
      (<String, Object?>{'status': 'connected', 'url': doorUrl}, 'connected', true),
      (<String, Object?>{'status': 'no funnel', 'url': doorUrl}, 'no funnel', true),
    ]) {
      await t.pumpWidget(const SizedBox());
      await card(t, door);
      expect(find.byWidgetPredicate((w) => w is Lab && w.text == word), findsOneWidget, reason: word);
      expect(connect, open ? findsNothing : findsOneWidget, reason: word);
      expect(revoke, open ? findsOneWidget : findsNothing, reason: word);
      expect(find.text(doorUrl), open ? findsOneWidget : findsNothing, reason: word);
      expect(copyToken, findsNothing, reason: '$word: no token but the one an open answered');
    }
  });
}
