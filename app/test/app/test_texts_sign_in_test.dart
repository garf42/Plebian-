// PL-07, AG-04: Texts connects by the owner's Google sign-in in Plebian's own browser.
// The Google circle opens the live view on the sign-in's throwaway page with the wheel
// already the owner's; when the server has the cookies it closes the view, the page
// goes, and the feeds row shows the emoji the server reports. Pasted cookies post as
// typed (G015).
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/strings.dart';
import 'package:plebian/ui/admin.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/parts.dart';

import '../support/expand.dart';
import '../support/fakes.dart';
import '../support/fixtures.dart';
import '../support/screens.dart';

void main() {
  testWidgets('the Google circle opens the sign-in view, which closes when the server ends it', (t) async {
    phone(t);
    final routes = fixtures();
    final cards = (routes['GET /v1/setup'] as Map)['cards'] as List;
    for (final c in cards) {
      if ((c as Map)['id'] == 'texts') c['status'] = 'not connected';
    }
    final api = FakeApi(routes);
    final m = await model(api);
    screens['Settings, open']!.$2!(m);
    final nav = NavLog();
    await t.pumpWidget(host(m, screens['Settings, open']!.$1(), nav: nav));
    await t.pumpAndSettle();
    await expandAll(t);
    final connect = find.byWidgetPredicate((w) => w is Act && w.label == '${S.connect} ${S.texts.toLowerCase()}');
    expect(connect, findsOneWidget);
    (t.widget(connect) as Act).onTap();
    await t.pumpAndSettle();
    expect(find.byType(BrowserPage), findsOneWidget);
    expect(api.sockQueries['/v1/browser/live'], {'sign_in': 'texts'});
    // The wheel is the owner's from the start: the keys field is there without a take.
    expect(find.byWidgetPredicate((w) => w is Field && w.label == S.keys), findsOneWidget);
    expect(api.socks['/v1/browser/live']!.sent.map((s) => jsonDecode(s as String)['type']), isNot(contains('take')));
    for (final c in cards) {
      if ((c as Map)['id'] == 'texts') c['status'] = 'emoji 🦊';
    }
    await api.socks['/v1/browser/live']!.end();
    await t.pumpAndSettle();
    expect(find.byType(BrowserPage), findsNothing);
    expect(find.textContaining('🦊'), findsWidgets);
  });

  testWidgets('pasted cookies post as typed', (t) async {
    phone(t);
    final api = FakeApi();
    final m = await model(api);
    screens['Settings, open']!.$2!(m);
    await t.pumpWidget(host(m, screens['Settings, open']!.$1()));
    await t.pumpAndSettle();
    await expandAll(t);
    final field = t.widget<Field>(find.byWidgetPredicate((w) => w is Field && w.label == S.cookies));
    field.controller!.text = 'SID=a; HSID=b';
    final save = find.byWidgetPredicate((w) => w is Act && w.label == '${S.save} ${S.texts.toLowerCase()}');
    (t.widget(save) as Act).onTap();
    await t.pumpAndSettle();
    expect(api.sent('/v1/setup/texts').single.body, {'cookies': 'SID=a; HSID=b'});
  });
}
