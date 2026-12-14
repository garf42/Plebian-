// Every screen against the fake server's fixture JSON: what it shows comes from
// the API (MR-1: the same store rendered twice gives identical trees), and
// raising the system font scale clips nothing and keeps every control reachable (MR-2).
// Each screen's structure and order follow the reference prototype
// (docs/design/reference/App.dc.html).
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/link.dart';
import 'package:plebian/strings.dart';
import 'package:plebian/ui/admin.dart';
import 'package:plebian/ui/common.dart';
import 'package:plebian/ui/journal.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/parts.dart';
import 'package:plebian/ui/shape.dart';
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

Act act(WidgetTester t, bool Function(String) label) => t.widget<Act>(find.byWidgetPredicate((w) => w is Act && label(w.label)));

Glass glassOf(WidgetTester t, String text) => t.widget<Glass>(find.ancestor(of: find.text(text), matching: find.byType(Glass)).first);

void main() {
  testWidgets("chat: today's row on top, then the thread, the owner's words with their quote, a draft, and the composer", (t) async {
    phone(t);
    final m = await model(FakeApi());
    await t.pumpWidget(host(m, const Shell(), tuned: still));
    await t.pumpAndSettle();
    expect(find.text('SUNDAY'), findsOneWidget);
    expect(find.text('NOV 15'), findsOneWidget, reason: "the day row's date, as Journal shows it");
    expect(find.descendant(of: find.byType(DayRow), matching: find.byType(Mark)), findsOneWidget, reason: 'the day row marks its tap');
    expect(find.bySemanticsLabel(RegExp('1 ${S.tapsCount}')), findsOneWidget, reason: 'the day row reads its taps');
    expect(t.getRect(find.text('SUNDAY')).top, lessThan(t.getRect(find.text('Morning. 28 orders wait on your word.')).top), reason: "today's row tops the thread");
    expect(find.byType(Claim), findsNothing, reason: "claims wait on the day's page");
    expect(find.text('hold them till monday'), findsOneWidget);
    expect(find.text('Who is the second voice at 2:09?'), findsOneWidget);
    // The owner's message shows the quote it answered, in the quote's colour.
    final sent = find.ancestor(of: find.text('he said fifty'), matching: find.byType(Message));
    final quote = t.widget<QuoteBox>(find.descendant(of: sent, matching: find.byType(QuoteBox)));
    expect(quote.kind, Kind.yellow);
    expect(quote.text, 'Dale quoted the culvert pipe.');
    // A draft shows exactly what it would run, under its step, with the circle that discusses it.
    const shown = '{"command":"echo \'culvert pipe: twenty foot, fifty\' >> orders.txt"}';
    expect(find.text(shown), findsOneWidget);
    expect(find.text('DRAFT · RUN ECHO'), findsOneWidget);
    expect(find.bySemanticsLabel('${S.discuss}: $shown'), findsOneWidget);
    expect(find.bySemanticsLabel(S.send), findsOneWidget);
  });

  testWidgets('discussing an item quotes it in its own colour', (t) async {
    phone(t);
    final m = await model(FakeApi());
    await t.pumpWidget(host(m, const Shell(), tuned: still));
    await t.pumpAndSettle();
    act(t, (l) => l.startsWith('${S.answer}: Who is')).onTap();
    await t.pumpAndSettle();
    expect(m.quote?.tone, Kind.yellow.name, reason: 'a question is yellow');
    expect(t.widget<QuoteBox>(find.descendant(of: find.byType(Composer), matching: find.byType(QuoteBox))).kind, Kind.yellow);
    act(t, (l) => l == 'hold them till monday').onTap();
    await t.pumpAndSettle();
    expect(t.widget<QuoteBox>(find.descendant(of: find.byType(Composer), matching: find.byType(QuoteBox))).kind, Kind.orange, reason: "the owner's words are orange");
  });

  testWidgets('the day page: header, the entry, claims, then taps and messages in time order, the heard door', (t) async {
    phone(t);
    final m = await model(FakeApi());
    await t.pumpWidget(host(m, const DayPage('2026-11-15'), tuned: still));
    await t.pumpAndSettle();
    double top(Finder f) => t.getRect(f).top;
    final order = [
      top(find.text('SUNDAY')),
      top(find.text('You held the orders till Monday.')),
      top(find.byType(Claim)),
      top(find.text('Morning. 28 orders wait on your word.')),
      top(find.byType(TapGrow)),
      top(find.bySemanticsLabel('${S.heardTitle} 2')),
    ];
    expect(order, orderedEquals([...order]..sort()));
    expect(find.byType(HeardLine), findsNothing, reason: 'heard lines appear only inside taps and behind the door');
    final entry = t.getRect(find.ancestor(of: find.text('You held the orders till Monday.'), matching: find.byType(Glass)).first).width;
    expect(entry, lessThanOrEqualTo(t.getRect(find.byType(Claim)).width * G.agent + .5), reason: 'the entry is at most 86% wide');
  });

  testWidgets('journal: a search hit opens the page it names', (t) async {
    phone(t);
    // Two pages from the hit's own moment: no clock on the phone could have worked it out.
    final api = FakeApi();
    (((api.routes['GET /v1/search']! as Map)['heard'] as Map)['hits'] as List).first['day'] = '2026-11-13';
    final m = await model(api);
    m.setTab(1);
    await t.pumpWidget(host(m, const Shell(), tuned: still));
    await t.pumpAndSettle();
    m.search.text = 'culvert';
    await t.pumpAndSettle();
    act(t, (l) => l.contains('culvert pipe three forty')).onTap();
    await t.pumpAndSettle();
    expect(find.byWidgetPredicate((w) => w is DayPage && w.date == '2026-11-13'), findsOneWidget);
  });

  testWidgets('journal: a search hit from a v0.1.3 box, which names no day, still opens one', (t) async {
    phone(t);
    final api = FakeApi();
    // 03:30 on the phone's clock, before the cut: the day before's page.
    (((api.routes['GET /v1/search']! as Map)['heard'] as Map)['hits'] as List).first
      ..remove('day')
      ..['at'] = DateTime(2026, 11, 15, 3, 30).toIso8601String();
    final m = await model(api);
    m.setTab(1);
    await t.pumpWidget(host(m, const Shell(), tuned: still));
    await t.pumpAndSettle();
    m.search.text = 'culvert';
    await t.pumpAndSettle();
    act(t, (l) => l.contains('culvert pipe three forty')).onTap();
    await t.pumpAndSettle();
    expect(find.byWidgetPredicate((w) => w is DayPage && w.date == '2026-11-14'), findsOneWidget);
  });

  testWidgets('journal: day rows carry their line; search rows are coloured by source, taps included, and a tap opens on Taps', (t) async {
    phone(t);
    final m = await model(FakeApi());
    m.setTab(1);
    await t.pumpWidget(host(m, const Shell(), tuned: still));
    await t.pumpAndSettle();
    expect(find.descendant(of: find.byType(JournalPane), matching: find.text('Dale quoted the culvert pipe.')), findsOneWidget, reason: "Sunday's line");
    m.search.text = 'culvert';
    await t.pumpAndSettle();
    final results = find.byType(JournalPane);
    Kind kindOf(String text) => t.widget<Glass>(find.ancestor(of: find.descendant(of: results, matching: find.text(text)), matching: find.byType(Glass)).first).kind;
    expect(kindOf('what did dale quote for the culvert pipe'), Kind.orange);
    expect(kindOf('culvert pipe three forty'), Kind.blue);
    expect(kindOf('Dale quoted the culvert pipe'), Kind.clear);
    act(t, (l) => l.startsWith('${S.tap}${S.dot}')).onTap();
    await t.pumpAndSettle();
    expect(m.search.text, isEmpty);
    expect(m.journalTaps, isTrue);
    expect(m.tapsOpen, contains('taps:t1'));
    expect(find.byType(HeardLine), findsWidgets, reason: 'the tap is open');
  });

  testWidgets('proposals: pending items counted, decided ones behind the archive door; deny is a signed skip', (t) async {
    phone(t);
    final api = FakeApi();
    final m = await model(api);
    m
      ..setTab(4)
      ..toggleSection('proposals');
    await t.pumpWidget(host(m, const Shell(), tuned: still));
    await t.pumpAndSettle();
    expect(find.descendant(of: find.byType(CountBadge), matching: find.text('2')), findsOneWidget);
    expect(find.text('Search could suggest the taps near a day you open.'), findsNothing, reason: 'decided items are in the archive');
    expect(find.bySemanticsLabel('${S.archive} 2'), findsOneWidget);
    act(t, (l) => l.startsWith('${S.security}${S.dot}Tailscale')).onTap();
    await t.pumpAndSettle();
    act(t, (l) => l == '${S.deny}: Tailscale has a security patch out.').onTap();
    await t.pumpAndSettle();
    final skip = api.sent('/v1/admin/skip').single;
    expect(skip.headers['X-Plebian-Signature'], isNotNull, reason: 'signed like approve');
    act(t, (l) => l == '${S.archive} 2').onTap();
    await t.pumpAndSettle();
    expect(find.byType(ArchivePage), findsOneWidget);
    expect(glassOf(t, 'Search could suggest the taps near a day you open.').kind, Kind.green);
    expect(glassOf(t, 'An Omi firmware update is out.').kind, Kind.red);
    expect(glassOf(t, 'An Omi firmware update is out.').open, isFalse);
  });

  testWidgets('a decision sweeps the proposal to its colour, then it is consumed into the archive door', (t) async {
    phone(t);
    final api = FakeApi();
    final m = await model(api);
    m
      ..setTab(4)
      ..toggleSection('proposals');
    await t.pumpWidget(host(m, const Shell(), tuned: still));
    await t.pumpAndSettle();
    ((api.routes['GET /v1/week']! as Map)['brief'] as List).cast<Map>().firstWhere((b) => b['id'] == 'p1')['state'] = 'approved';
    m.refresh();
    await t.pump();
    await t.pump();
    expect(glassOf(t, 'Tailscale has a security patch out.').kind, Kind.green, reason: 'it sweeps to green in place');
    await t.pumpAndSettle();
    expect(find.text('Tailscale has a security patch out.'), findsNothing, reason: 'consumed');
    expect(find.bySemanticsLabel('${S.archive} 3'), findsOneWidget, reason: "the door's count goes up");
    expect(find.descendant(of: find.byType(CountBadge), matching: find.text('1')), findsOneWidget);
  });

  testWidgets('every glass box joins the scene with its kind, and a box on two pages keeps its identity', (t) async {
    phone(t);
    final scene = Scene();
    final m = await model(FakeApi());
    await t.pumpWidget(host(m, const Shell(), scene: scene, tuned: still));
    await t.pumpAndSettle();
    final ids = {for (final b in scene.bodies) b.id};
    expect(ids, containsAll(['days:2026-11-15', 'chat:comp']), reason: "today's row is Journal's Sunday row");
    final comp = scene.bodies.firstWhere((b) => b.id == 'chat:comp');
    expect(comp.kind, Kind.vivid);
    expect(comp.rect, isNotNull);
    expect(scene.bodies.where((b) => b.nested), isNotEmpty, reason: 'boxes inside boxes say so');
    m.setTab(1);
    await t.pumpAndSettle();
    expect(scene.bodies.where((b) => b.id == 'days:2026-11-15'), hasLength(2), reason: 'the same day row on chat and in Journal');
    await t.pumpWidget(const SizedBox());
    expect(scene.bodies, isEmpty, reason: 'a box leaves the scene with its screen');
  });

  testWidgets('a notification opens chat at its message', (t) async {
    phone(t);
    final m = await model(FakeApi());
    m.setTab(1);
    await t.pumpWidget(host(m, const Shell(), tuned: still));
    await t.pumpAndSettle();
    m.openAt('1');
    await t.pumpAndSettle();
    expect(m.tab, 0);
    expect(m.focus, isNull);
    expect(t.getRect(find.text('Morning. 28 orders wait on your word.')).top, greaterThan(0));
  });

  // n.app D32 kill test: on the dock the level the Omi sends is the firmware's held one (omi@2fd0a9d
  // battery.c battery_soc_policy), not the battery's charge, so the page reads charging in its
  // status and draws no level; a level the Omi never sent (-1) is no level either.
  testWidgets("the Omi page: charging is a status, with no level; a level only when one was read", (t) async {
    phone(t);
    final m = await model(FakeApi());
    m
      ..on({...omiLive, 'battery': 66, 'charging': true})
      ..setTab(3);
    await t.pumpWidget(host(m, const Shell(), tuned: still));
    await t.pumpAndSettle();
    expect(find.text('LIVE · CHARGING'), findsOneWidget);
    expect(find.text('66%'), findsNothing, reason: "the dock's held level is not the battery's");
    expect(find.text('BATTERY'), findsNothing);
    m.on({...omiLive, 'battery': 66, 'charging': false});
    await t.pumpAndSettle();
    expect(find.text('LIVE'), findsOneWidget);
    expect(find.text('66%'), findsOneWidget, reason: 'off the dock the level is the battery');
    m.on({...omiLive, 'state': 'out_of_range', 'connected': false, 'battery': -1});
    await t.pumpAndSettle();
    expect(find.text('OUT OF RANGE'), findsOneWidget);
    expect(find.text('BATTERY'), findsNothing, reason: 'no level read yet');
    expect(find.text('-1%'), findsNothing);
  });

  testWidgets("the Omi page's firmware card: Plebian's build of the Omi's own revision, installed by its circle", (t) async {
    phone(t);
    final m = await model(FakeApi());
    screens['Omi']!.$2!(m);
    await t.pumpWidget(host(m, const Shell(), tuned: still));
    await t.pumpAndSettle();
    expect(find.text('FIRMWARE'), findsOneWidget, reason: "the head's row only: this release carries no package");
    final f = await model(FakeApi());
    screens['Omi, firmware']!.$2!(f);
    await t.pumpWidget(host(f, const Shell(), tuned: still));
    await t.pumpAndSettle();
    expect(find.text('FIRMWARE'), findsNWidgets(2), reason: "the head's row and the card");
    // Below Omi's app's battery line, on the charger: Omi's app updates (n.firmware D13).
    f.link.omi!
      ..battery = firmwareMinBattery - 1
      ..charging = true;
    f.toggleSection('firmware');
    await t.pumpAndSettle();
    expect(find.text('PLEBIAN · 2.0.10'), findsOneWidget);
    act(t, (l) => l == '${S.install}: ${S.firmware} 2.0.10').onTap();
    await t.pumpAndSettle();
    expect(f.link.firmware, isNull, reason: 'the Omi came back on the package: nothing left to offer');
    expect(find.text('FIRMWARE'), findsOneWidget, reason: 'the card is gone');
  });

  testWidgets('the nav marks the current page and moves between them', (t) async {
    phone(t);
    final m = await model(FakeApi());
    await t.pumpWidget(host(m, const Shell(), tuned: still));
    await t.pumpAndSettle();
    await t.tap(find.bySemanticsLabel(S.menu));
    await t.pumpAndSettle();
    expect(t.widget<Act>(find.byWidgetPredicate((w) => w is Act && w.label == S.chat)).selected, isTrue);
    await t.tap(find.bySemanticsLabel(RegExp('^${S.tasks}')));
    await t.pumpAndSettle();
    expect(m.tab, 2);
  });

  testWidgets("the open nav's labels are drawn at one size, the row scaled as one with its gaps", (t) async {
    for (final scale in const [1.0, 2.0]) {
      phone(t, textScale: scale);
      final m = await model(FakeApi()); // its open tasks put their dot after TASKS
      m.toggleNav();
      await t.pumpWidget(host(m, const Shell(), tuned: still));
      await t.pumpAndSettle();
      double h(String label) => t.getRect(find.descendant(of: find.byType(NavPill), matching: find.text(label.toUpperCase()))).height;
      for (final label in const [S.journal, S.tasks, S.omi]) {
        expect(h(label), moreOrLessEquals(h(S.chat), epsilon: .01), reason: '$label at text scale $scale');
      }
      // Each item stands at least the pill's margin, scaled with the row, past the one before.
      final items = find.descendant(of: find.byType(NavPill), matching: find.byWidgetPredicate((w) => w is Act && w.label != S.menu));
      final rects = [for (final e in items.evaluate()) t.getRect(find.byWidget(e.widget))];
      final fit = rects.first.width / t.renderObject<RenderBox>(items.first).size.width;
      expect(rects, hasLength(NavPill.pages.length));
      for (var k = 1; k < rects.length; k++) {
        expect(rects[k].left - rects[k - 1].right, greaterThanOrEqualTo(G.margin * fit - .01), reason: 'gap before item $k at text scale $scale');
      }
      await t.pumpWidget(const SizedBox());
    }
  });

  for (final MapEntry(key: name, value: (screen, prep)) in screens.entries) {
    testWidgets('MR-1 $name: the same store renders the same tree', (t) async {
      phone(t);
      final a = await model(FakeApi());
      prep?.call(a);
      await t.pumpWidget(host(a, screen(), tuned: still));
      await t.pumpAndSettle();
      await onView[name]?.call(t);
      final first = tree(t);
      await t.pumpWidget(const SizedBox());
      final b = await model(FakeApi());
      prep?.call(b);
      await t.pumpWidget(host(b, screen(), tuned: still));
      await t.pumpAndSettle();
      await onView[name]?.call(t);
      expect(tree(t), first);
    });

    testWidgets('MR-2 $name: at twice the font size nothing clips and every control is reachable', (t) async {
      phone(t, textScale: 2);
      final m = await model(FakeApi());
      prep?.call(m);
      await t.pumpWidget(host(m, screen(), tuned: still));
      await t.pumpAndSettle();
      await onView[name]?.call(t);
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
