// PL-06: hands-on work is a link to the owner's coding agent's remote session, where it
// has one. An approved change in the archive whose brief item carries a link (its issue,
// or the session its mechanic printed) has the open circle, which opens that link in the
// phone's browser; one without a link has none.
import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/services.dart';
import 'package:plebian/strings.dart';
import 'package:plebian/ui/admin.dart';
import 'package:plebian/ui/kit.dart';

import '../support/fakes.dart';
import '../support/fixtures.dart';

void main() {
  testWidgets('an approved change opens its hands-on link in the browser', (t) async {
    phone(t);
    const link = 'https://claude.ai/code/session_01ABC?from=cli';
    final routes = fixtures();
    final week = routes['GET /v1/week']! as Map<String, Object?>;
    week['brief'] = [
      {'id': 'c1', 'lane': 'ideas', 'text': 'A morning look.', 'replay': 'waiting for CI on plebian/brief-c1', 'state': 'approved', 'link': link},
      {'id': 'c2', 'lane': 'security', 'text': 'Update x/net.', 'replay': 'issue #41', 'state': 'approved'},
    ];
    final opened = <Object?>[];
    t.binding.defaultBinaryMessenger.setMockMethodCallHandler(const MethodChannel('org.plebian.app/service'), (call) async {
      if (call.method == 'view') opened.add(call.arguments);
      return null;
    });
    final m = await model(FakeApi(routes));
    await t.pumpWidget(host(m, const ArchivePage(), tuned: still));
    await t.pumpAndSettle();
    final open = find.byWidgetPredicate((w) => w is Act && w.label.startsWith('${S.open}: '));
    expect(open, findsOneWidget, reason: 'only the change with a link has the open circle');
    expect(t.widget<Act>(open).label, '${S.open}: A morning look.');
    t.widget<Act>(open).onTap();
    await t.pumpAndSettle();
    expect(opened, [link]);
  });

  // Only the join opens plain http (a login URL from a control server that serves it so).
  testWidgets('a hands-on link opens only over https', (t) async {
    final opened = <String>[];
    t.binding.defaultBinaryMessenger.setMockMethodCallHandler(const MethodChannel('org.plebian.app/service'), (call) async {
      opened.add('${call.method} ${call.arguments}');
      return null;
    });
    await LinkService.view('http://example.com/issue/41');
    await LinkService.join('http://10.0.2.2:9911/auth/a1');
    expect(opened, ['join http://10.0.2.2:9911/auth/a1']);
    final kt = File('android/app/src/main/kotlin/org/plebian/app/MainActivity.kt').readAsStringSync();
    expect(kt, contains('scheme == "https" || (call.method == "join" && scheme == "http")'));
  });
}
