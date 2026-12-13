// n.app D54, D55 kill test (G314): the setup cards drawn are the ones the server lists that
// the app names, so a server of another version draws nothing it cannot serve (a v0.1.3
// server lists no door, and lists mail and calendar the app no longer names); and every
// string in S is one the app's code draws, so no string of a pulled part stays behind.
import 'dart:io';

import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/strings.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/parts.dart';
import 'package:plebian/ui/shell.dart';

import '../support/fakes.dart';
import '../support/fixtures.dart';

/// The grow bubble each card draws, by its title.
const named = {'texts': S.texts, 'door': S.claude, 'storage': S.storage, 'backups': S.backups, 'updates': S.updates};

/// Settings with every section open over [cards]: the titles of its grow bubbles, and the
/// labels of its circles, in lower case.
Future<Set<String>> drawn(WidgetTester t, List<Map<String, Object?>> cards) async {
  phone(t);
  final routes = fixtures()..['GET /v1/setup'] = {'cards': cards};
  final m = await model(FakeApi(routes));
  m.setTab(4);
  for (final s in const ['proposals', 'model', 'pair', 'feeds', 'claude', 'system', 'spend']) {
    m.toggleSection(s);
  }
  await t.pumpWidget(const SizedBox());
  await t.pumpWidget(host(m, const Shell(), tuned: still));
  await t.pumpAndSettle();
  return {
    for (final g in t.widgetList<Grow>(find.byType(Grow, skipOffstage: false))) g.title.toLowerCase(),
    for (final a in t.widgetList<Act>(find.byType(Act, skipOffstage: false))) a.label.toLowerCase(),
  };
}

Map<String, Object?> listed(String id) => {'id': id, 'status': 'not connected', 'required': const {'server', 'pair', 'model'}.contains(id)};

void main() {
  testWidgets('every card is one the server lists', (t) async {
    final shown = await drawn(t, [for (final id in const ['server', 'pair', 'model', 'omi', 'texts', 'door', 'storage', 'backups', 'updates']) listed(id)]);
    for (final MapEntry(key: id, value: open) in named.entries) {
      expect(shown, contains(open.toLowerCase()), reason: 'the server lists $id: its card is drawn');
    }
  });

  testWidgets('a card the server does not list is not drawn', (t) async {
    // A v0.1.3 server: no door; mail, calendar and search, which this app names nowhere.
    final old = [for (final id in const ['server', 'pair', 'model', 'omi', 'mail', 'calendar', 'texts', 'storage', 'backups', 'updates', 'search']) listed(id)];
    var shown = await drawn(t, old);
    expect(shown, isNot(contains(named['door']!.toLowerCase())), reason: 'a server without a door draws no Claude card');
    expect(shown.where((l) => RegExp(r'mail|calendar|google|browser|search').hasMatch(l)), isEmpty, reason: 'nothing of a pulled card');
    expect(shown, contains(named['texts']!.toLowerCase()));
    // Only the required cards: nothing but Model and Pair.
    shown = await drawn(t, [for (final id in const ['server', 'pair', 'model']) listed(id)]);
    for (final MapEntry(key: id, value: open) in named.entries) {
      expect(shown, isNot(contains(open.toLowerCase())), reason: 'unlisted $id is drawn');
    }
  });

  test('every string in S is drawn by the app', () {
    final names = RegExp(r'static const (\w+)').allMatches(File('lib/strings.dart').readAsStringSync()).map((m) => m[1]!).where((n) => n != 'all');
    final code = [
      for (final f in Directory('lib').listSync(recursive: true).whereType<File>())
        if (f.path.endsWith('.dart') && !f.path.endsWith('strings.dart')) f.readAsStringSync(),
    ].join('\n');
    expect([for (final n in names) if (!RegExp('\\bS\\.$n\\b').hasMatch(code)) n], isEmpty, reason: 'strings no code draws');
  });
}
