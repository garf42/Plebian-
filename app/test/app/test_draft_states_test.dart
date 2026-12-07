// n.app D20, D21 kill test: a draft is drawn waiting on the owner only while it waits.
// Every state the server writes to a draft or sends on a draft event is one the app names,
// read from the server's own source, so a state it adds fails here instead of falling
// through to pending; a
// draft the loop released past the question line, or superseded by the same call drafted
// again, never ran and no one turned it down: a closed clear record.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/ui/common.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/parts.dart';
import 'package:plebian/ui/shape.dart';

import '../support/fakes.dart';
import '../support/fixtures.dart' as fx;

/// Every state the server gives a draft, read from its non-test Go source: what it writes
/// to the drafts table (each UPDATE that sets state, in any column order and over any
/// lines, and each INSERT) and what it sends on a draft event (each emit of "draft" whose
/// body names a state; the app draws what it is sent). A state is a literal, settleDraft's
/// state argument, or a variable its function assigns literals to. Anything this reading
/// cannot resolve to literals (a state from a parameter outside settleDraft, an UPDATE built
/// from pieces, a draft event whose body is not a map literal) is listed as unread, so a
/// new shape fails the test instead of passing unseen.
({Set<String> written, Set<String> sent, List<String> unread}) serverDraftStates() {
  final written = <String>{}, sent = <String>{}, unread = <String>[];
  final sources = {
    for (final f in Directory('../server').listSync(recursive: true).whereType<File>())
      if (f.path.endsWith('.go') && !f.path.endsWith('_test.go')) f.path: f.readAsStringSync(),
  };
  String funcAt(String src, int i) {
    final start = src.lastIndexOf('\nfunc ', i), end = src.indexOf('\nfunc ', i);
    return src.substring(start < 0 ? 0 : start, end < 0 ? src.length : end);
  }

  bool inSettle(String fn) => RegExp(r'^\nfunc \([^)]*\) settleDraft\(').hasMatch(fn);
  // The literals a function assigns to [name]; any other assignment to it is unread.
  void resolve(String name, String fn, Set<String> into, String what) {
    final at = RegExp('\\b$name\\s*(?::=|=(?!=))\\s*').allMatches(fn).toList();
    if (at.isEmpty) unread.add('$what, assigned nothing');
    for (final a in at) {
      final lit = RegExp(r'^"(\w+)"').firstMatch(fn.substring(a.end));
      lit == null ? unread.add('$what, assigned other than a literal') : into.add(lit[1]!);
    }
  }

  // settleDraft writes and sends the state each call passes it (its third parameter).
  final settled = <String>{};
  String? param;
  for (final MapEntry(key: path, value: src) in sources.entries) {
    final sig = RegExp(r'\nfunc \([^)]*\) settleDraft\(([^)]*)\)').firstMatch(src);
    if (sig != null) param = sig[1]!.split(',')[2].trim().split(RegExp(r'\s+')).first;
    final calls = RegExp(r'\.settleDraft\(').allMatches(src).length;
    final read = RegExp(r'\.settleDraft\([^,()]+,[^,()]+,\s*(?:"(\w+)"|(\w+))\s*,').allMatches(src).toList();
    if (read.length != calls) unread.add('$path: a call to settleDraft whose state is not read');
    for (final m in read) {
      m[1] != null ? settled.add(m[1]!) : resolve(m[2]!, funcAt(src, m.start), settled, '$path: settleDraft passed ${m[2]}');
    }
  }
  if (param == null) unread.add('settleDraft is gone: the states it wrote are not read');

  for (final MapEntry(key: path, value: src) in sources.entries) {
    // Each UPDATE of drafts: the state its SET clause gives, wherever in the clause.
    for (final m in RegExp(r'UPDATE\s+drafts\b', caseSensitive: false).allMatches(src)) {
      final open = src.lastIndexOf('`', m.start) > src.lastIndexOf('"', m.start) ? '`' : '"';
      final close = src.indexOf(open, m.start);
      if (close < 0 || RegExp(r'^\s*\+').hasMatch(src.substring(close + 1))) {
        unread.add('$path: an UPDATE of drafts built from pieces');
        continue;
      }
      final set = src.substring(m.start, close).split(RegExp(r'\bWHERE\b', caseSensitive: false)).first;
      for (final st in RegExp(r'\bstate\s*=\s*', caseSensitive: false).allMatches(set)) {
        final v = set.substring(st.end), lit = RegExp(r"^'(\w+)'").firstMatch(v);
        if (lit != null) {
          written.add(lit[1]!);
        } else if (v.startsWith('?') && inSettle(funcAt(src, m.start))) {
          written.addAll(settled);
        } else {
          unread.add('$path: an UPDATE of drafts setting state to ${v.split(RegExp(r'[\s,]')).first}');
        }
      }
    }
    // Each INSERT of a draft: the state among its values.
    for (final m in RegExp(r'INTO\s+drafts\s*\(([^)]*)\)\s*VALUES\s*\(', caseSensitive: false).allMatches(src)) {
      final cols = [for (final c in m[1]!.split(',')) c.trim()], vals = <String>[];
      var depth = 0, from = m.end, quoted = false;
      for (var i = m.end; i < src.length && depth >= 0; i++) {
        final c = src[i];
        if (c == "'") quoted = !quoted;
        if (quoted) continue;
        if (c == '(') depth++;
        if (c == ')') depth--;
        if ((c == ',' && depth == 0) || depth < 0) {
          vals.add(src.substring(from, i).trim());
          from = i + 1;
        }
      }
      final at = cols.indexOf('state');
      final lit = at < 0 || vals.length != cols.length ? null : RegExp(r"^'(\w+)'$").firstMatch(vals[at]);
      lit == null ? unread.add('$path: a draft inserted with its state not a literal') : written.add(lit[1]!);
    }
    for (final _ in RegExp(r'INTO\s+drafts\b(?!\s*\([^)]*\)\s*VALUES\s*\()', caseSensitive: false).allMatches(src)) {
      unread.add('$path: a draft inserted other than with its columns and VALUES');
    }
    // Each draft event: the state its body names (a body that names none changes no state).
    for (final m in RegExp(r'[Ee]mit\((?:[^()]|\([^()]*\))*?"draft",\s*').allMatches(src)) {
      final head = RegExp(r'map\[string\](?:any|interface\{\})\{').matchAsPrefix(src, m.end);
      if (head == null) {
        unread.add('$path: a draft event whose body is not a map literal');
        continue;
      }
      var depth = 0;
      final top = <int>[];
      for (var i = head.end; i < src.length && depth >= 0; i++) {
        final c = src[i];
        if ('{(['.contains(c)) depth++;
        if ('})]'.contains(c)) depth--;
        if (depth == 0 && src.startsWith('"state":', i)) top.add(i);
      }
      final fn = funcAt(src, m.start);
      for (final k in top) {
        final v = src.substring(k + '"state":'.length).trimLeft();
        final lit = RegExp(r'^"(\w+)"').firstMatch(v), name = RegExp(r'^(\w+)\s*[,}]').firstMatch(v);
        if (lit != null) {
          sent.add(lit[1]!);
        } else if (name != null && name[1] == param && inSettle(fn)) {
          sent.addAll(settled);
        } else if (name != null) {
          resolve(name[1]!, fn, sent, '$path: a draft event with state ${name[1]}');
        } else {
          unread.add('$path: a draft event with state ${v.split(RegExp(r'[\s,}]')).first}');
        }
      }
    }
  }
  return (written: written, sent: sent, unread: unread);
}

Glass glassOf(WidgetTester t, String text) => t.widget<Glass>(find.ancestor(of: find.text(text), matching: find.byType(Glass)).first);

void main() {
  test('every state the server gives a draft is one the app names, and the app names no other', () {
    final (:written, :sent, :unread) = serverDraftStates();
    expect(unread, isEmpty, reason: 'every write and every event of a draft state is read');
    final app = {for (final s in DraftState.values) s.name};
    expect(sent.difference(app), isEmpty, reason: 'the server sends these draft states, which the app does not name');
    expect(written.difference(app), isEmpty, reason: 'the server writes these draft states, which the app does not name');
    expect(app.difference(written.union(sent)), isEmpty, reason: 'the app names these draft states, which the server never gives');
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
        await t.pumpWidget(host(m, Scaffold(body: ListView(children: [EventItem({...e, 'state': s.name})])), tuned: still));
        await t.pumpAndSettle();
        final g = glassOf(t, text);
        expect((g.kind, g.open), (kind, open), reason: '${e['step']} draft ${s.name}');
        expect(find.text(word), findsOneWidget, reason: '${e['step']} draft ${s.name} reads $word');
      }
    }
  });

  // What server/loop emits when the question line passes (released) or when the agent drafts
  // the same call again (superseded): the draft's id and its state.
  for (final state in ['released', 'superseded']) {
    testWidgets('the loop closing a waiting draft as $state closes it in the thread', (t) async {
      phone(t);
      final m = await model(FakeApi());
      final shown = fx.thread.firstWhere((e) => e['draft_id'] == 12)['shown'] as String;
      Widget draft() => host(m, Scaffold(body: ListView(children: [EventItem(m.thread.firstWhere((e) => e['draft_id'] == 12))])), tuned: still);
      await t.pumpWidget(draft());
      await t.pumpAndSettle();
      expect(glassOf(t, shown).open, isTrue);
      m.on({'id': '90', 'at': '2026-11-16T07:11:00-05:00', 'type': 'draft', 'draft_id': 12, 'state': state});
      await t.pumpWidget(draft());
      await t.pumpAndSettle();
      expect((glassOf(t, shown).kind, glassOf(t, shown).open), (Kind.clear, false));
      expect(find.text('PENDING'), findsNothing, reason: 'a $state draft no longer waits on the owner');
    });
  }

  testWidgets('a state this build does not name is never drawn waiting on the owner', (t) async {
    phone(t);
    final m = await model(FakeApi());
    final e = fx.thread.firstWhere((e) => e['draft_id'] == 12);
    await t.pumpWidget(host(m, Scaffold(body: ListView(children: [EventItem({...e, 'state': 'unnamed'})])), tuned: still));
    await t.pumpAndSettle();
    final g = glassOf(t, e['shown'] as String);
    expect((g.kind, g.open), (Kind.clear, false));
    expect(t.widget<StatusItem>(find.byType(StatusItem)).status, isNull, reason: 'no word: the app cannot know which is true');
  });
}
