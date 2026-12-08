// n.app D10, PL-07: a pairing link names the box's tailnet address at port 80 (the tailnet's
// HTTP port). Dart's Uri drops a scheme's default port, so a check for an explicit port would
// refuse every tailnet link; the emulator tests use random ports and never see it.
// n.app D15, D16, PL-08: on a box reached over SSH alone, `plebian pair` prints the link in the
// owner's terminal, and an owner typing from the phone copies it there and pastes it into Code:
// the first-run page takes a pasted link as it takes a scanned one, line breaks, indents and
// spaces from the terminal's wrap included (a link has none of its own).
import 'dart:convert';
import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/services.dart';
import 'package:plebian/strings.dart';
import 'package:plebian/ui/admin.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/shape.dart';
import 'package:plebian/ui/stage.dart';

import '../support/fakes.dart';
import '../support/fixtures.dart' show testPublicKey;

void main() {
  test('a tailnet pairing link at port 80 is taken', () {
    final p = parsePair('plebian://pair?addr=100.64.0.1:80&code=K7QX');
    expect(p, isNotNull, reason: 'the tailnet link was refused');
    expect(p!.$1.host, '100.64.0.1');
    expect(p.$1.port, 80);
    expect(p.$2, 'K7QX');
  });

  test('a link on another port is taken with that port', () {
    final p = parsePair('plebian://pair?addr=127.0.0.1:40401&code=A');
    expect(p?.$1.port, 40401);
  });

  test('a link without a port, a path, a code or the pair host is refused', () {
    for (final s in [
      'plebian://pair?addr=100.64.0.1&code=A',
      'plebian://pair?addr=100.64.0.1:80/x&code=A',
      'plebian://pair?addr=100.64.0.1:80',
      'plebian://other?addr=100.64.0.1:80&code=A',
      'http://pair?addr=100.64.0.1:80&code=A',
    ]) {
      expect(parsePair(s), isNull, reason: s);
    }
  });

  // Claude Code's own changelog records wrapped URLs copied with spaces at the line breaks and
  // with the leading whitespace of each line; a plain terminal hands over its line breaks.
  test('a link the terminal wrapped is taken whole', () {
    const code = 'MFRGGZDFMZTWQ2LKNNWG23TPOA';
    for (final s in [
      'plebian://pair?addr=100.64.0.1:80&co\nde=$code',
      'plebian://pair?addr=100.64.0.1:80&code=MFRGGZDFM\r\n     ZTWQ2LKNNWG23TPOA',
      'plebian://pair?addr=100.64.0.1:80&code=MFRGGZ DFMZTWQ2LKNNWG23TPOA ',
      '  plebian://pair?addr=100.64.\n\t0.1:80&code=$code\n',
    ]) {
      final p = parsePair(s);
      expect(p, isNotNull, reason: 'the wrapped link was refused: ${jsonEncode(s)}');
      expect('${p!.$1.host}:${p.$1.port}|${p.$2}', '100.64.0.1:80|$code', reason: jsonEncode(s));
    }
  });

  testWidgets('a link pasted into Code pairs the phone on first run', (t) async {
    phone(t);
    HttpOverrides.global = null; // the pairing goes out over the network, to a box on loopback
    final asked = <Map<String, dynamic>>[];
    final box = (await t.runAsync(() => HttpServer.bind(InternetAddress.loopbackIPv4, 0)))!;
    addTearDown(() => box.close(force: true));
    box.listen((q) async {
      asked.add({'path': q.uri.path, ...jsonDecode(await utf8.decoder.bind(q).join()) as Map<String, dynamic>});
      q.response
        ..headers.contentType = ContentType.json
        ..write(jsonEncode({'token': 'tok-1', 'device_id': 'dev-1'}));
      await q.response.close();
    });
    // As copied from the owner's SSH session: the terminal broke it where its line ended.
    final link = 'plebian://pair?addr=127.0.0.1:${box.port}&code=K7QX\n    ABCD';
    t.binding.defaultBinaryMessenger.setMockMethodCallHandler(SystemChannels.platform, (call) async => switch (call.method) {
          'Clipboard.getData' => {'text': link},
          'Clipboard.hasStrings' => {'value': true},
          _ => null,
        });
    final vault = MemoryVault();
    bool? paired;
    await t.pumpWidget(MaterialApp(
      theme: theme(),
      builder: (context, child) => Stage(scene: Scene(), tuned: still, child: child!),
      home: Pairing(vault: vault, signer: FakeSigner(), child: PairPage(onPaired: (ok) => paired = ok)),
    ));
    await t.pumpAndSettle();

    await t.longPress(find.byType(TextField));
    await t.pumpAndSettle();
    final paste = find.text('Paste');
    expect(paste, findsOneWidget, reason: 'a long press on Code offers Paste');
    await t.tap(paste);
    await t.pumpAndSettle();
    await t.tap(find.byWidgetPredicate((w) => w is Act && w.label == '${S.pair} ${S.code.toLowerCase()}'));
    for (var i = 0; i < 50 && paired == null; i++) {
      await t.runAsync(() => Future<void>.delayed(const Duration(milliseconds: 20)));
      await t.pump();
    }
    expect(asked, [
      {'path': '/v1/pair', 'code': 'K7QXABCD', 'public_key': testPublicKey, 'name': asked.isEmpty ? '' : asked.first['name']},
    ], reason: 'the pasted link reached the box it names, with its code');
    expect(paired, isTrue);
    expect(await vault.read('token'), 'tok-1');
    expect(await vault.read('server'), 'http://127.0.0.1:${box.port}');
    await t.pump(HttpClient().idleTimeout); // the pairing's kept-alive connection idles out on dart:io's own timeout
  });
}
