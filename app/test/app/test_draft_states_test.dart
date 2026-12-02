// n.app D20, D21 kill test: a draft is drawn waiting on the owner only while it waits.
// Every state the server writes to a draft is one the app names, read from the server's
// own source, so a state it adds fails here instead of falling through to pending; a
// draft the loop released past the question line, or superseded by the same call drafted
// again, never ran and no one turned it down: a closed clear record.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/ui/common.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/shape.dart';

import '../support/fakes.dart';
import '../support/fixtures.dart' as fx;

/// Every state the server writes to a draft, read from its non-test Go source: the SQL
/// that writes one as a literal, and each state a call to settleDraft passes, as a literal
/// or as the variable the calling function assigns. A state written any other way (a
/// parameter outside settleDraft) is a failure: this reading would miss it.
(Set<String>, List<String>) serverDraftStates() {
  final states = <String>{}, unread = <String>[];
  final files = Directory('../server').listSync(recursive: true).whereType<File>().where((f) => f.path.endsWith('.go') && !f.path.endsWith('_test.go'));
  for (final f in files) {
    final src = f.readAsStringSync();
    String funcAt(int i) {
      final start = src.lastIndexOf('\nfunc ', i);
      final end = src.indexOf('\nfunc ', i);
      return src.substring(start < 0 ? 0 : start, end < 0 ? src.length : end);
    }

    for (final m in RegExp(r"UPDATE drafts SET state\s*=\s*('(\w+)'|\?)").allMatches(src)) {
      if (m[2] != null) {
        states.add(m[2]!);
      } else if (!RegExp(r'^\nfunc \([^)]*\) settleDraft\(').hasMatch(funcAt(m.start))) {
        unread.add('${f.path}: a draft state set from a parameter outside settleDraft');
      }
    }
    for (final m in RegExp(r'INSERT INTO drafts\(([^)]*)\)\s*VALUES\(([^)]*)\)').allMatches(src)) {
      final cols = [for (final c in m[1]!.split(',')) c.trim()], vals = [for (final v in m[2]!.split(',')) v.trim()];
      final v = vals[cols.indexOf('state')];
      v.startsWith("'") ? states.add(v.replaceAll("'", '')) : unread.add('${f.path}: a draft inserted with state $v');
    }
    for (final m in RegExp(r'\.settleDraft\([^,]+,[^,]+,\s*(?:"(\w+)"|(\w+))').allMatches(src)) {
      if (m[1] != null) {
        states.add(m[1]!);
        continue;
      }
      final assigned = RegExp('\\b${m[2]}\\s*:?=\\s*"(\\w+)"').allMatches(funcAt(m.start)).map((a) => a[1]!).toList();
      assigned.isEmpty ? unread.add('${f.path}: settleDraft passed ${m[2]}, assigned no literal') : states.addAll(assigned);
    }
  }
  return (states, unread);
}

Glass glassOf(WidgetTester t, String text) => t.widget<Glass>(find.ancestor(of: find.text(text), matching: find.byType(Glass)).first);

void main() {
  test('every state the server writes to a draft is one the app names, and the app names no other', () {
    final (server, unread) = serverDraftStates();
    expect(unread, isEmpty, reason: 'every write of a draft state is read');
    final app = {for (final s in DraftState.values) s.name};
    expect(server.difference(app), isEmpty, reason: 'the server writes these draft states, which the app does not name');
    expect(app.difference(server), isEmpty, reason: 'the app names these draft states, which the server never writes');
  });

  testWidgets('only a waiting draft is open; released and superseded close as clear records', (t) async {
    phone(t);
    final m = await model(FakeApi());
    // As each state reads: its colour, open, its word (LAB uppercases it).
    const expected = {
      'waiting': (Kind.yellow, true, 'PENDING'),
      'ran': (Kind.green, false, 'PLACED'),
      'declined': (Kind.red, false, 'DROPPED'),
      'failed': (Kind.red, false, 'FAILED'),
      'released': (Kind.clear, false, 'DROPPED'),
      'superseded': (Kind.clear, false, 'DROPPED'),
    };
    final mail = fx.thread.firstWhere((e) => e['draft_id'] == 12), cart = fx.thread.firstWhere((e) => e['draft_id'] == 13);
    for (final s in DraftState.values) {
      final (kind, open, word) = expected[s.name] ?? (fail('no reading named for the draft state ${s.name}'));
      for (final (e, text) in [(mail, mail['shown'] as String), (cart, 'item=deck-screws-3in&qty=2&pickup=monday')]) {
        await t.pumpWidget(host(m, Scaffold(body: ListView(children: [EventItem({...e, 'state': s.name})]))));
        await t.pumpAndSettle();
        final g = glassOf(t, text);
        expect((g.kind, g.open), (kind, open), reason: '${e['step']} draft ${s.name}');
        expect(find.text(word), findsOneWidget, reason: '${e['step']} draft ${s.name} reads $word');
      }
    }
  });

  testWidgets('the loop releasing a waiting draft closes it in the thread', (t) async {
    phone(t);
    final m = await model(FakeApi());
    final shown = fx.thread.firstWhere((e) => e['draft_id'] == 12)['shown'] as String;
    Widget draft() => host(m, Scaffold(body: ListView(children: [EventItem(m.thread.firstWhere((e) => e['draft_id'] == 12))])));
    await t.pumpWidget(draft());
    await t.pumpAndSettle();
    expect(glassOf(t, shown).open, isTrue);
    // What server/loop emits when the question line passes: the draft's id and its state.
    m.on({'id': '90', 'at': '2026-11-16T07:11:00-05:00', 'type': 'draft', 'draft_id': 12, 'state': 'released'});
    await t.pumpWidget(draft());
    await t.pumpAndSettle();
    expect((glassOf(t, shown).kind, glassOf(t, shown).open), (Kind.clear, false));
    expect(find.text('PENDING'), findsNothing, reason: 'a released draft no longer waits on the owner');
  });

  testWidgets('a state this build does not name is never drawn waiting on the owner', (t) async {
    phone(t);
    final m = await model(FakeApi());
    final e = fx.thread.firstWhere((e) => e['draft_id'] == 12);
    await t.pumpWidget(host(m, Scaffold(body: ListView(children: [EventItem({...e, 'state': 'unnamed'})]))));
    await t.pumpAndSettle();
    final g = glassOf(t, e['shown'] as String);
    expect((g.kind, g.open), (Kind.clear, false));
    expect(find.text('PENDING'), findsNothing);
  });
}
