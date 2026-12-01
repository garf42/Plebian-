// Every screen against the fake server's fixture JSON: what it shows comes from
// the API (MR-1: the same store rendered twice gives identical trees), and
// raising the system font scale clips nothing and keeps every control reachable (MR-2).
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/strings.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/parts.dart';
import 'package:plebian/ui/shell.dart';

import '../support/fakes.dart';
import '../support/screens.dart';

String tree(WidgetTester t) => [
      for (final w in t.allWidgets)
        switch (w) {
          Text(:final data) => 'T:$data',
          Act(:final label) => 'A:$label',
          _ => w.runtimeType.toString(),
        },
    ].join('\n');

void main() {
  testWidgets('chat shows today, the claims, the thread with its stamps, and the composer', (t) async {
    phone(t);
    final m = await model(FakeApi());
    await t.pumpWidget(host(m, const Shell()));
    await t.pumpAndSettle();
    expect(find.text('SUNDAY'), findsOneWidget);
    expect(find.text('NOV 15 · LIVE'), findsOneWidget);
    expect(find.text('Dale quoted the culvert pipe.'), findsOneWidget, reason: 'the held line, a claim');
    expect(find.text('Morning. 28 orders wait on your word.'), findsOneWidget);
    expect(find.text('hold them till monday'), findsOneWidget);
    expect(find.text('Who is the second voice at 2:09?'), findsOneWidget);
    expect(find.byType(Mark), findsWidgets, reason: 'the tap mark over the day');
    expect(find.bySemanticsLabel(RegExp('1 ${S.tapsCount}')), findsOneWidget, reason: 'the day row reads its taps');
    expect(find.bySemanticsLabel(S.send), findsOneWidget);
  });

  testWidgets('discussing an item quotes it in its own colour', (t) async {
    phone(t);
    final m = await model(FakeApi());
    await t.pumpWidget(host(m, const Shell()));
    await t.pumpAndSettle();
    t.widget<Act>(find.byWidgetPredicate((w) => w is Act && w.label.startsWith('${S.answer}: Dale quoted'))).onTap();
    await t.pumpAndSettle();
    expect(m.quote?.tone, Kind.yellow.name, reason: 'a claim is yellow');
    expect(t.widget<QuoteBox>(find.byType(QuoteBox)).kind, Kind.yellow);
    t.widget<Act>(find.byWidgetPredicate((w) => w is Act && w.label == 'hold them till monday')).onTap();
    await t.pumpAndSettle();
    expect(t.widget<QuoteBox>(find.byType(QuoteBox)).kind, Kind.orange, reason: "the owner's words are orange");
  });

  testWidgets('a notification opens chat at its message', (t) async {
    phone(t);
    final m = await model(FakeApi());
    m.setTab(1);
    await t.pumpWidget(host(m, const Shell()));
    await t.pumpAndSettle();
    m.openAt('1');
    await t.pumpAndSettle();
    expect(m.tab, 0);
    expect(m.focus, isNull);
    expect(t.getRect(find.text('Morning. 28 orders wait on your word.')).top, greaterThan(0));
  });

  testWidgets('the nav marks the current page and moves between them', (t) async {
    phone(t);
    final m = await model(FakeApi());
    await t.pumpWidget(host(m, const Shell()));
    await t.pumpAndSettle();
    await t.tap(find.bySemanticsLabel(S.menu));
    await t.pumpAndSettle();
    expect(t.widget<Act>(find.byWidgetPredicate((w) => w is Act && w.label == S.chat)).selected, isTrue);
    await t.tap(find.bySemanticsLabel(RegExp('^${S.tasks}')));
    await t.pumpAndSettle();
    expect(m.tab, 2);
  });

  for (final MapEntry(key: name, value: (screen, prep)) in screens.entries) {
    testWidgets('MR-1 $name: the same store renders the same tree', (t) async {
      phone(t);
      final a = await model(FakeApi());
      prep?.call(a);
      await t.pumpWidget(host(a, screen()));
      await t.pumpAndSettle();
      final first = tree(t);
      await t.pumpWidget(const SizedBox());
      final b = await model(FakeApi());
      prep?.call(b);
      await t.pumpWidget(host(b, screen()));
      await t.pumpAndSettle();
      expect(tree(t), first);
    });

    testWidgets('MR-2 $name: at twice the font size nothing clips and every control is reachable', (t) async {
      phone(t, textScale: 2);
      final m = await model(FakeApi());
      prep?.call(m);
      await t.pumpWidget(host(m, screen()));
      await t.pumpAndSettle();
      expect(t.takeException(), isNull, reason: 'no overflow');
      for (final e in find.byType(Act).evaluate().toList()) {
        await t.ensureVisible(find.byWidget(e.widget));
        await t.pumpAndSettle();
        final box = e.renderObject! as RenderBox;
        expect(box.hasSize && box.size.width > 0 && box.size.height > 0, isTrue, reason: '${(e.widget as Act).label} has no area');
      }
      expect(t.takeException(), isNull);
    });
  }
}
