// n.app D3 kill test: what waits on the owner's word is not drawn like what is
// settled. A held line of a page is a claim: a yellow bubble, read
// "heard · speaker". A heard line is blue: a bubble while its row is open, a
// square once settled. When an item settles its corners morph from bubble to
// square over T (and a new colour sweeps in over the same T).
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/ui/common.dart';
import 'package:plebian/ui/journal.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/shape.dart';

import '../support/fakes.dart';
import '../support/fixtures.dart' as fx;

Glass glassOf(WidgetTester t, String text) =>
    t.widget<Glass>(find.ancestor(of: find.text(text), matching: find.byType(Glass)).first);

GlassPainter painterOf(WidgetTester t, String text) => t
    .widget<CustomPaint>(find.ancestor(of: find.text(text), matching: find.byWidgetPredicate((w) => w is CustomPaint && w.painter is GlassPainter)).first)
    .painter! as GlassPainter;

void main() {
  testWidgets('heard lines: open rows are blue bubbles, settled rows blue squares, read as heard', (t) async {
    phone(t);
    final m = await model(FakeApi());
    await t.pumpWidget(host(m, Scaffold(body: ListView(children: [...heardLines(fx.heardRow('h1')), ...heardLines(fx.heardRow('h2', settled: true, speaker: 'marcus'))])), tuned: still));
    await t.pumpAndSettle();
    const line = 'The twenty foot culvert pipe three forty';
    final boxes = t.widgetList<Glass>(find.ancestor(of: find.text(line), matching: find.byType(Glass))).toList();
    expect(boxes, hasLength(2));
    expect(boxes.first.kind, Kind.blue);
    expect(boxes.first.open, isTrue, reason: 'a heard line waiting on the owner stays open');
    expect(boxes.last.kind, Kind.blue);
    expect(boxes.last.open, isFalse, reason: 'a settled heard line is a square');
    expect(find.text('DALE'), findsOneWidget, reason: 'inside a tap the colour says heard; the label names the speaker');
    expect(find.bySemanticsLabel(RegExp('^heard · dale')), findsOneWidget, reason: 'and it is read "heard · speaker"');
    await t.pumpWidget(host(m, Scaffold(body: ListView(children: heardLines(fx.heardRow('h1'), nested: false))), tuned: still));
    await t.pumpAndSettle();
    expect(find.text('HEARD · DALE'), findsOneWidget, reason: 'on its own page a heard line says so');
    expect(find.bySemanticsLabel(RegExp('^heard · dale')), findsWidgets);
  });

  testWidgets('a held entry line is a claim: a yellow bubble; settled lines are clear squares', (t) async {
    phone(t);
    final m = await model(FakeApi());
    final entry = (fx.page()['entry'] as List).cast<Map<String, dynamic>>();
    await t.pumpWidget(host(m, Scaffold(body: ListView(children: [Claim(entry[0])])), tuned: still));
    await t.pumpAndSettle();
    final claim = glassOf(t, 'Dale quoted the culvert pipe.');
    expect(claim.kind, Kind.yellow);
    expect(claim.open, isTrue);
    expect(find.text('HEARD · DALE'), findsOneWidget);
  });

  testWidgets('on the day page the settled lines are a clear square; the held one a claim', (t) async {
    phone(t);
    final m = await model(FakeApi());
    await t.pumpWidget(host(m, const DayPage('2026-11-15'), tuned: still));
    await t.pumpAndSettle();
    final settled = glassOf(t, 'You held the orders till Monday.');
    expect(settled.kind, Kind.clear);
    expect(settled.open, isFalse);
    final held = glassOf(t, 'Dale quoted the culvert pipe.');
    expect(held.kind, Kind.yellow);
    expect(held.open, isTrue);
  });

  testWidgets('with reduced motion the morph is a short fade', (t) async {
    phone(t);
    final m = await model(FakeApi());
    Widget box(bool open) => host(m, MediaQuery(data: const MediaQueryData(disableAnimations: true), child: Scaffold(body: Glass(kind: Kind.green, open: open, child: const Text('x')))), tuned: still);
    await t.pumpWidget(box(true));
    await t.pumpWidget(box(false));
    await t.pump(M.fade);
    expect(painterOf(t, 'x').r, square, reason: 'done within the fade, not T');
    expect(M.fade, lessThan(look.t));
  });

  testWidgets('settling morphs the corners from bubble to square over T, and the colour sweeps', (t) async {
    phone(t);
    final m = await model(FakeApi());
    Widget box(bool open, Kind kind) => host(m, Scaffold(body: Glass(kind: kind, open: open, child: const Text('fifty should do it'))), tuned: still);
    await t.pumpWidget(box(true, Kind.yellow));
    expect(painterOf(t, 'fifty should do it').r, bubble);
    await t.pumpWidget(box(false, Kind.green));
    await t.pump(look.t ~/ 2);
    final mid = painterOf(t, 'fifty should do it');
    expect(mid.r, inExclusiveRange(square, bubble), reason: 'mid-morph');
    expect(mid.old, isNotNull, reason: 'the old colour is still being swept away');
    expect(mid.e, inExclusiveRange(0, 1));
    await t.pump(look.t);
    final end = painterOf(t, 'fifty should do it');
    expect(end.r, square);
    expect(end.color, K.green);
    expect(end.old, isNull);
  });
}
