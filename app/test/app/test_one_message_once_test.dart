// PL-01: one thread. A sent message is drawn once, whichever comes first: the
// event stream's echo of it or the POST's answer, a retry's answer included.
import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/ui/parts.dart';
import 'package:plebian/ui/shell.dart';

import '../support/fakes.dart';

/// Answers POST /v1/messages only when [answer] is called; the first answer can
/// be a lost connection.
class _HeldApi extends FakeApi {
  final _gates = <Completer<void>>[];
  bool lose = false;
  void answer() => _gates.removeAt(0).complete();

  @override
  Future<dynamic> send(String method, String path, {Object? json, raw, Map<String, String> headers = const {}}) async {
    if (path != '/v1/messages') return super.send(method, path, json: json, raw: raw, headers: headers);
    calls.add(Call(method, path, json, headers));
    if (lose) {
      lose = false;
      throw const SocketException('reset');
    }
    final g = Completer<void>();
    _gates.add(g);
    await g.future;
    return {'id': '1'};
  }
}

Map<String, Object?> _echo(String id) =>
    {'id': '9', 'type': 'message', 'from': 'owner', 'text': 'first', 'client_msg_id': id, 'at': '2026-12-04T02:39:20Z', 'notify': false};

final _mine = find.byWidgetPredicate((w) => w is Message && w.mine && w.text == 'first');

void main() {
  testWidgets('an echo that lands before the POST answers leaves the message drawn once', (t) async {
    phone(t);
    final api = _HeldApi();
    final m = await model(api);
    await t.pumpWidget(host(m, const Shell(), tuned: still));
    await t.pumpAndSettle();
    m.composer.text = 'first';
    final id = m.send()!;
    await t.pump();
    api.socks['/v1/events']!.push(jsonEncode(_echo(id)));
    await t.pump();
    expect(_mine, findsOneWidget, reason: 'echoed, while its POST waits on the answer');
    api.answer();
    await t.pumpAndSettle();
    expect(m.pending, isEmpty);
    expect(_mine, findsOneWidget);
  });

  testWidgets('a POST whose answer is lost, echoed before its retry answers, leaves the message drawn once', (t) async {
    phone(t);
    final api = _HeldApi()..lose = true;
    final m = await model(api);
    await t.pumpWidget(host(m, const Shell(), tuned: still));
    // A live link: the echo comes on a stream already up, so it retries nothing itself.
    api.socks['/v1/events']!.push(jsonEncode({'id': '8', 'type': 'presence', 'working': false}));
    await t.pumpAndSettle();
    m.composer.text = 'first';
    final id = m.send()!;
    await t.pump();
    api.socks['/v1/events']!.push(jsonEncode(_echo(id)));
    await t.pump();
    expect(_mine, findsOneWidget, reason: 'echoed, while its POST waits on the retry');
    await t.pump(const Duration(seconds: 1)); // the outbox's first retry (Backoff)
    expect(api.sent('/v1/messages'), hasLength(2));
    api.answer();
    await t.pumpAndSettle();
    expect(m.pending, isEmpty);
    expect(_mine, findsOneWidget);
  });

  testWidgets('an answer before its echo leaves the message drawn once', (t) async {
    phone(t);
    final api = _HeldApi();
    final m = await model(api);
    await t.pumpWidget(host(m, const Shell(), tuned: still));
    await t.pumpAndSettle();
    m.composer.text = 'first';
    final id = m.send()!;
    await t.pump();
    api.answer();
    await t.pumpAndSettle();
    expect(_mine, findsOneWidget);
    api.socks['/v1/events']!.push(jsonEncode(_echo(id)));
    await t.pumpAndSettle();
    expect(m.pending, isEmpty);
    expect(_mine, findsOneWidget);
  });
}
