// n.app D1 kill test: every control on every screen does something. Each
// control (an Act: the app's only control type) is pressed on a fresh screen
// against the fake server; afterwards a request went out, a page was pushed
// or popped, a socket frame was sent, the composer quoted something, the page
// or a section changed, an item was selected, or what the screen shows
// changed. Everything that opens is opened first, so the circles inside are
// pressed too. Re-pressing the selected nav item is exempt.
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/model.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/parts.dart';

import '../support/expand.dart';
import '../support/fakes.dart';
import '../support/screens.dart';

Future<(FakeApi, AppModel, NavLog)> mount(WidgetTester t, String name) async {
  final s = screens[name]!;
  phone(t);
  final api = FakeApi();
  final m = await model(api);
  s.$2?.call(m);
  m.composer.text = 'in my own words';
  final nav = NavLog();
  await t.pumpWidget(const SizedBox()); // a fresh tree: no state carried over
  await t.pumpWidget(host(m, s.$1(), nav: nav, tuned: still));
  await t.pumpAndSettle();
  await onView[name]?.call(t);
  await expandAll(t); // every section, tap and form open; every item selected
  // Every field whose own circle acts on it holds the owner's words, as the
  // composer does: a save, pair or connect circle acts on what was typed.
  for (final f in t.widgetList<Field>(find.byType(Field))) {
    if (f.actions.isNotEmpty && f.controller != null && f.controller!.text.isEmpty) f.controller!.text = 'in my own words';
  }
  await t.pumpAndSettle();
  return (api, m, nav);
}

String signature(WidgetTester t, FakeApi api, AppModel m, NavLog nav) => [
      api.calls.length,
      nav.events,
      m.quote?.id,
      m.tab,
      m.navOpen,
      m.journalTaps,
      m.settingsOpen.join(','),
      m.link.outbox.items.length,
      clipboard,
      api.socks.values.fold<int>(0, (a, s) => a + s.sent.length),
      for (final w in t.allWidgets)
        switch (w) {
          Text(:final data) => data,
          Act(:final label, :final selected, :final expanded) => '$label/$selected/$expanded',
          EditableText(:final controller) => controller.text,
          _ => null,
        },
    ].join('|');

/// What the last copy circle put on the clipboard.
String? clipboard;

void main() {
  setUp(() {
    clipboard = null;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(SystemChannels.platform, (c) async {
      if (c.method == 'Clipboard.setData') clipboard = (c.arguments as Map)['text'] as String?;
      return null;
    });
  });

  for (final name in screens.keys) {
    testWidgets('$name: every control has an effect', (t) async {
      var (_, _, _) = await mount(t, name);
      final n = find.byType(Act).evaluate().length;
      expect(n, greaterThan(0), reason: '$name has controls');
      for (var i = 0; i < n; i++) {
        final (api, m, nav) = await mount(t, name);
        final el = find.byType(Act).evaluate().elementAt(i);
        final act = el.widget as Act;
        if (act.selected == true || !offered(el)) continue;
        final before = signature(t, api, m, nav);
        act.onTap();
        await t.pumpAndSettle();
        expect(signature(t, api, m, nav), isNot(before), reason: '$name: control "${act.label}" changed nothing');
      }
    });

    testWidgets('$name: every long-press makes a tap', (t) async {
      var (_, _, _) = await mount(t, name);
      final n = find.byType(Act).evaluate().length;
      for (var i = 0; i < n; i++) {
        final (api, _, _) = await mount(t, name);
        final act = t.widget<Act>(find.byType(Act).at(i));
        if (act.onLongPress == null) continue;
        act.onLongPress!();
        await t.pumpAndSettle();
        expect(api.sent('/v1/taps'), hasLength(1), reason: '$name: long-press on "${act.label}" made no tap');
        expect((api.sent('/v1/taps').single.body as Map)['how'], 'app');
      }
    });
  }
}
