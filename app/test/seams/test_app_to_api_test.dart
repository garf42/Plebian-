// Seam n.app -> n.api: every call the app makes reaches the real server and is taken.
// The day is lived through the app's client code (pair, Boot, Link, the Outbox, the
// Omi's live audio and stored files, signed actions with a real key). Then every control
// on every screen is pressed over the server's own answers, as the D1 kill test presses
// them, and each call the screens formed goes to the real server exactly as formed.
// Every endpoint API.md names is among the app's calls, and every call is one it names.
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/api.dart';
import 'package:plebian/model.dart';
import 'package:plebian/services.dart';
import 'package:plebian/strings.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/parts.dart';

import '../support/expand.dart';
import '../support/fakes.dart';
import '../support/real_server.dart';
import '../support/screens.dart';
import '../support/seam_story.dart';
import '../support/shape.dart';

/// What the owner types into each field, by its form and label: the fixtures' own
/// accounts, so the server can take what the screen sends. Empty stays empty.
Map<String, String> typed(RealServer s, String disk) {
  final s3 = s.fixture('s3');
  return {
    'model:${S.endpoint}': '${s.at('model', '/anthropic')}',
    'model:${S.key}': '${s.fixture('model')['key']}',
    'storage:${S.endpoint}': '${s.at('s3')}',
    'storage:${S.bucket}': 'plebian',
    'storage:${S.key}': '${s3['user']}',
    'storage:${S.secret}': '${s3['key']}',
    'storage:${S.region}': 'us-east-1',
    'backups:${S.secondDisk}': disk,
    'backups:${S.offsite}': '',
    'updates:${S.githubToken}': '', // no repository to check a token against
    'updates:${S.mechanic}': 'in my own words',
  };
}

/// The form a field belongs to: a setup form's id, `model`, or ''.
String formOf(Element field) {
  var form = '';
  field.visitAncestorElements((a) {
    final n = a.widget.runtimeType.toString();
    if (n == '_Model') form = 'model';
    if (n == '_SetupForm') form = (a.widget as dynamic).id as String;
    return form.isEmpty;
  });
  return form;
}

/// One call a screen made.
typedef Made = (String method, String path, Object? body, Map<String, String> headers);

void main() {
  RealServer? s;
  Lived? l;
  final made = <Made>[], read = <String>{}, readBytes = <String>{};
  final readQueries = <String, Map<String, String>?>{}; // each read's query, as the app formed it

  setUpAll(() async {
    HttpOverrides.global = null; // the real network: this driver's other side is a real server
    if (realServerSkip != null) return;
    s = await RealServer.start();
    l = await liveTheDay(s!);
    await readAll(l!);
  });
  tearDownAll(() async {
    await l?.m.link.close();
    await s?.close();
  });

  final disk = Directory.systemTemp.createTempSync('plebian-disk').path;
  Future<(FakeApi, AppModel)> mount(WidgetTester t, String name) async {
    final screen = realScreens(l!)[name]!;
    phone(t);
    final api = FakeApi(l!.routes);
    final m = await model(api);
    screen.$2?.call(m);
    m.composer.text = 'what did dale say about the culvert';
    await t.pumpWidget(const SizedBox());
    await t.pumpWidget(host(m, screen.$1(), tuned: still));
    await t.pumpAndSettle();
    await onView[name]?.call(t);
    await expandAll(t);
    final values = typed(s!, disk);
    for (final el in find.byType(Field).evaluate()) {
      final f = el.widget as Field, c = f.controller;
      if (c == null || c.text.isNotEmpty) continue;
      c.text = values['${formOf(el)}:${f.label}'] ?? 'in my own words';
    }
    await t.pumpAndSettle();
    return (api, m);
  }

  void keep(FakeApi api) {
    for (final c in api.calls) {
      made.add((c.method, c.path, c.body, c.headers));
    }
    read.addAll(api.reads);
    readQueries.addAll(api.queries);
    readBytes.addAll(api.bytesRead);
  }

  // The screens are listed once the day is lived; each is its own test.
  for (final name in screens.keys) {
    testWidgets('$name: every control, over the real answers', (t) async {
      var (api, _) = await mount(t, name);
      keep(api);
      final n = find.byType(Act).evaluate().length;
      for (var i = 0; i < n; i++) {
        final (api, m) = await mount(t, name);
        final el = find.byType(Act).evaluate().elementAtOrNull(i);
        if (el == null || !offered(el)) continue;
        final act = el.widget as Act;
        act.onTap();
        await t.pumpAndSettle();
        // What a control quoted goes with the owner's words, as the composer sends it.
        if (m.quote != null) m.send();
        act.onLongPress?.call();
        await t.pumpAndSettle();
        keep(api);
      }
    }, skip: realServerSkip != null);
  }

  // n.api D6: a deploy the server cannot act on is answered when it is sent. Taken and
  // then dropped where the owner never looks, a body the app formed wrong passed every
  // test (the Deploy circle sent the ready item as a candidate until 835bf79).
  test('a deploy that names no ready item is refused when it is sent', () async {
    final ready = [for (final b in ((l!.routes['GET /v1/week'] as Json)['brief'] as List).cast<Json>()) if (b['state'] == 'ready') b['id']];
    expect(ready, isNotEmpty, reason: 'the day left an item ready to deploy');
    for (final body in [
      {'candidate': ready.first}, // the ready item named as a candidate
      {'item': 'c1'}, // an item that is no candidate
      {'item': ready.first, 'candidate': '/nowhere.tar.gz'}, // both
    ]) {
      await expectLater(signed(l!.api, l!.signer, '/v1/admin/deploy', body), throwsA(isA<ApiError>().having((e) => e.status, 'status', 400)),
          reason: 'deploy $body');
    }
  }, skip: realServerSkip);

  test('every call the screens made, sent to the real server as formed, is taken', () async {
    final h = HttpApi(s!.base, await l!.vault.read('token'));
    final seen = <String>{}, refused = <String>[], answered = <String>{};
    for (final (method, path, body, headers) in made) {
      // One signed action per item: the same action pressed on two screens is one word.
      final json = body is Uint8List ? ((jsonDecode(utf8.decode(body)) as Map)..removeWhere((k, _) => k == 'nonce' || k == 'at')) : body;
      final key = '$method $path ${jsonEncode(json)}';
      if (!seen.add(key)) continue;
      final sig = headers['X-Plebian-Signature'];
      final hs = sig == null ? headers : {...headers, 'X-Plebian-Signature': await l!.signer.sign(body as Uint8List)};
      int status;
      try {
        await h.send(method, path, json: body is Uint8List ? null : body, raw: body is Uint8List ? body : null, headers: hs);
        status = 200;
      } on ApiError catch (e) {
        status = e.status;
      }
      final p = pending['$method $path'];
      if (p == null && status != 200) refused.add('$key → $status');
      if (p != null && status == 200) refused.add('$key was taken: $p is closed, so take it out of `pending`');
      answered.add('$method $path');
    }
    for (final p in read) {
      if (p == '/v1/events') continue; // the events socket: the day read it live
      try {
        await (readBytes.contains(p) ? h.bytes(p, readQueries[p]) : h.get(p, readQueries[p]));
      } on ApiError catch (e) {
        refused.add('GET $p → ${e.status}');
      }
    }
    final quoted = {
      for (final (_, path, body, _) in made)
        if (path == '/v1/messages' && body is Map && body['quote'] is Map) (body['quote'] as Map)['kind'],
    };
    expect(quoted, containsAll(['line', 'draft', 'question', 'tap', 'heard']), reason: 'the screens quote every kind of item into a message');
    expect(answered, containsAll(['POST /v1/admin/approve', 'POST /v1/admin/skip', 'POST /v1/admin/deploy']),
        reason: 'the brief offers every signed action over the real answers');
    expect(refused, isEmpty, reason: refused.join('\n'));
  }, skip: realServerSkip);

  test('every endpoint API.md names is one the app calls, and the app calls nothing else', () {
    final api = apiEndpoints();
    final calls = <(String, String)>[
      for (final x in l!.api.calls) (x.method, x.path),
      for (final (m, p, _, _) in made) (m, p),
      for (final p in read) ('GET', p),
    ];
    final used = <String>{}, stray = <String>{};
    for (final (m, p) in calls) {
      final e = endpointOf(api, m, p);
      e == null ? stray.add('$m $p') : used.add('$e');
    }
    final unused = [for (final e in api) if (!used.contains('$e')) '$e'];
    expect(stray, isEmpty, reason: 'the app calls what API.md does not name');
    expect(unused, isEmpty, reason: 'API.md names what the app never calls in the run');
  }, skip: realServerSkip);
}
