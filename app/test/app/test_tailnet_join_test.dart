// The join (C11, D40, PL-07 step 2): on the first-run Pair page and in Settings, the
// Control field and the join circle start the node with that control server and open the
// node's login URL in the phone's browser (the view channel). Nothing asks for a key.
import 'package:flutter/widgets.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/device/tailnet.dart';
import 'package:plebian/node.dart';
import 'package:plebian/services.dart';
import 'package:plebian/strings.dart';
import 'package:plebian/ui/admin.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/parts.dart';
import 'package:plebian/ui/shell.dart';

import '../support/fake_node.dart';
import '../support/fakes.dart';
import '../support/fixtures.dart';

void main() {
  testWidgets("the join opens the node's login URL; nothing asks for a key", (t) async {
    phone(t);
    final opened = <Object?>[];
    t.binding.defaultBinaryMessenger.setMockMethodCallHandler(const MethodChannel('org.plebian.app/service'), (call) async {
      if (call.method == 'view') opened.add(call.arguments);
      return null;
    });
    final m = await model(FakeApi(fixtures()));
    final fake = FakeNode(startsWith: (n) => n
      ..state = 'NeedsLogin'
      ..login = 'http://10.0.2.2:9911/auth/a1');
    final node = PhoneNode.held(fake, m.vault, LinkService.view);
    await t.pumpWidget(host(m, PairPage(onPaired: (_) {}), tuned: still, node: node));
    await t.pumpAndSettle();

    Finder word(String w) => find.byWidgetPredicate((x) => x is Lab && x.text == w);
    expect(word(S.notJoined), findsOneWidget);
    final fields = t.widgetList<Field>(find.byType(Field)).map((f) => f.label).toList();
    expect(fields.where((l) => l.toLowerCase().contains('key')), isEmpty, reason: 'no field asks for a key: $fields');
    expect(fields, contains(S.control));

    await t.enterText(find.descendant(of: find.byWidgetPredicate((w) => w is Field && w.label == S.control), matching: find.byType(EditableText)),
        'http://10.0.2.2:9911');
    final join = find.byWidgetPredicate((w) => w is Disc && w.label == '${S.join}: ${S.tailnet.toLowerCase()}');
    expect(join, findsOneWidget);
    t.widget<Disc>(join).onTap();
    await t.pumpAndSettle();

    expect(fake.starts.single.control, 'http://10.0.2.2:9911');
    expect(fake.starts.single.dir, node.state);
    expect(await m.vault.read('control'), 'http://10.0.2.2:9911');
    expect(opened, ['http://10.0.2.2:9911/auth/a1'], reason: "the login URL opens in the phone's browser");

    // once the node runs, the row says so and the join is gone
    fake
      ..state = 'Running'
      ..login = null
      ..push();
    await t.pumpAndSettle();
    expect(word(S.joined), findsOneWidget);
    expect(join, findsNothing);
  });

  testWidgets("the phone key's expiry shows only when it has one", (t) async {
    phone(t);
    final m = await model(FakeApi(fixtures()));
    final rows = find.byWidgetPredicate((x) => x is Lab && x.text == S.phoneKeyExpires);
    for (final (exp, n) in [(null, 0), (DateTime.utc(2027, 3, 1), 1)]) {
      final fake = FakeNode(state: 'Running', keyExpiry: exp);
      await t.pumpWidget(const SizedBox());
      await t.pumpWidget(host(m, PairPage(onPaired: (_) {}), tuned: still, node: PhoneNode.held(fake, m.vault, (_) async {})));
      await t.pumpAndSettle();
      expect(rows, findsNWidgets(n), reason: '$exp');
    }
  });

  testWidgets("the box key's expiry shows, with its date, only while the pair card carries one", (t) async {
    phone(t);
    final row = find.byWidgetPredicate((x) => x is Lab && x.text == S.boxKeyExpires);
    for (final (exp, n) in [(null, 0), ('2027-05-14T09:00:00Z', 1)]) {
      final routes = fixtures();
      for (final c in ((routes['GET /v1/setup']! as Map)['cards'] as List).cast<Map>()) {
        if (c['id'] == 'pair') exp == null ? c.remove('box_key_expires') : c['box_key_expires'] = exp;
      }
      final m = await model(FakeApi(routes));
      m
        ..setTab(4)
        ..toggleSection('pair');
      await t.pumpWidget(const SizedBox());
      await t.pumpWidget(host(m, const Shell(), tuned: still));
      await t.pumpAndSettle();
      expect(row, findsNWidgets(n), reason: '$exp');
      if (exp != null) expect(find.text(longDate(DateTime.parse(exp).toLocal()).toUpperCase()), findsOneWidget);
    }
  });

  test('the status words', () {
    final now = DateTime.utc(2026, 12, 13);
    expect(tailnetWord(TailnetStatus({'state': 'Running'}), now), S.joined);
    expect(tailnetWord(TailnetStatus({'state': 'Starting'}), now), S.joining);
    expect(tailnetWord(TailnetStatus({'state': 'NeedsLogin'}), now), S.notJoined);
    expect(tailnetWord(TailnetStatus({'state': 'Running', 'key_expiry': '2026-12-01T00:00:00Z'}), now), S.keyExpired);
  });
}
