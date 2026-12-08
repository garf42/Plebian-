// PL-07, AG-04: Texts connects by the owner's Google sign-in in Plebian's own browser.
// The Google circle opens the live view on the sign-in's throwaway page with the wheel
// already the owner's; when the server has the cookies it closes the view, the page
// goes, and the feeds row shows the emoji the server reports. Pasted cookies post as
// typed (G015). A box without the browser offers no sign-in, only the cookies; a server
// that does not say offers it.
import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart' show SizedBox;
import 'package:plebian/api.dart';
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
    await t.pumpWidget(host(m, screens['Settings, open']!.$1(), nav: nav, tuned: still));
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
    await t.pumpWidget(host(m, screens['Settings, open']!.$1(), tuned: still));
    await t.pumpAndSettle();
    await expandAll(t);
    final field = t.widget<Field>(find.byWidgetPredicate((w) => w is Field && w.label == S.cookies));
    field.controller!.text = 'SID=a; HSID=b';
    final save = find.byWidgetPredicate((w) => w is Act && w.label == '${S.save} ${S.texts.toLowerCase()}');
    (t.widget(save) as Act).onTap();
    await t.pumpAndSettle();
    expect(api.sent('/v1/setup/texts').single.body, {'cookies': 'SID=a; HSID=b'});
  });

  // The Settings pane over a texts card whose sign_in is [can] (null: absent): the
  // Google circle is drawn as [circle] says, the cookies field always.
  Future<void> texts(WidgetTester t, bool? can, Matcher circle) async {
    phone(t);
    final routes = fixtures();
    for (final c in (routes['GET /v1/setup'] as Map)['cards'] as List) {
      if ((c as Map)['id'] == 'texts') can == null ? c.remove('sign_in') : c['sign_in'] = can;
    }
    final m = await model(FakeApi(routes));
    screens['Settings, open']!.$2!(m);
    await t.pumpWidget(host(m, screens['Settings, open']!.$1(), tuned: still));
    await t.pumpAndSettle();
    await expandAll(t);
    expect(find.byWidgetPredicate((w) => w is Act && w.label == '${S.connect} ${S.texts.toLowerCase()}'), circle);
    expect(find.byWidgetPredicate((w) => w is Field && w.label == S.cookies), findsOneWidget);
  }

  testWidgets('a box without its browser offers no Google sign-in, and takes the cookies', (t) => texts(t, false, findsNothing));

  // A server from before the card said is one whose sign-in may open.
  testWidgets('a texts card without sign_in still offers the Google sign-in', (t) => texts(t, null, findsOneWidget));

  testWidgets('leaving the sign-in before the server answers closes it quietly', (t) async {
    phone(t);
    final api = _ClosingApi();
    final m = await model(api);
    await t.pumpWidget(host(m, const BrowserPage(signIn: 'texts'), tuned: still));
    await t.pumpAndSettle();
    await t.pumpWidget(host(m, const SizedBox(), tuned: still));
    await t.pumpAndSettle();
    expect(t.takeException(), isNull);
  });
}

/// A live socket whose close ends its stream at once, as a socket still opening does.
class _ClosingSock implements Sock {
  final _in = StreamController<dynamic>(sync: true);
  @override
  Stream<dynamic> get messages => _in.stream;
  @override
  void add(Object data) {}
  @override
  Future<void> close() => _in.close();
}

class _ClosingApi extends FakeApi {
  @override
  Sock socket(String path, [Map<String, String>? query]) => path == '/v1/browser/live' ? _ClosingSock() : super.socket(path, query);
}
