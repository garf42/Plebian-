// PL-06: hands-on work is a link to the owner's coding agent's remote session, where it
// has one. An approved change in the archive whose brief item carries a link (its issue,
// or the session its mechanic printed) has the open circle, which opens that link in the
// phone's browser; one without a link has none.
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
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
}
