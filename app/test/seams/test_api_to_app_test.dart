// Seam n.api -> n.app: what the real server answers is what the app reads. The app's own
// client code (the pairing link, pair, Boot, Link, the event stream, AppModel) runs
// against the server under test; its fixtures are checked against the server's answers
// in the same run, and every screen renders from those answers.
import 'dart:io';

import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/api.dart';
import 'package:plebian/ui/journal.dart';

import '../support/expand.dart';
import '../support/fakes.dart';
import '../support/fixtures.dart';
import '../support/real_server.dart';
import '../support/screens.dart';
import '../support/seam_story.dart';
import '../support/shape.dart';

/// Shapes per endpoint (and `events`, the stream's events by type) from routes keyed as
/// FakeApi's are.
Map<String, Map<String, Set<String>>> byEndpoint(Map<String, Object?> routes, List<Endpoint> api) {
  final out = <String, Map<String, Set<String>>>{};
  for (final e in routes.entries) {
    final sp = e.key.indexOf(' ');
    final ep = endpointOf(api, e.key.substring(0, sp), e.key.substring(sp + 1));
    expect(ep, isNotNull, reason: '${e.key} is no endpoint API.md names');
    merge(out['$ep'] ??= {}, shapes(e.value));
  }
  return out;
}

void main() {
  RealServer? s;
  Lived? l;

  setUpAll(() async {
    HttpOverrides.global = null; // the real network: this driver's other side is a real server
    if (realServerSkip != null) return;
    s = await RealServer.start();
    l = await liveTheDay(s!);
    await readAll(l!);
  });
  tearDownAll(() async {
    await l?.m.link.close();
    await s?.close();
  });

  // serve.sh takes the zone whose hour, at some moment while it starts, is the turn's and
  // twelve more: the server's own page began twelve hours before that moment, or up to an
  // hour more, and nothing the day lived reaches the next turn.
  test("the harness's server stands half a day from the turn of its page", () async {
    final cut = DateTime.parse((await l!.get('/v1/today'))['cut'] as String);
    expect(s!.up.difference(cut) >= const Duration(hours: 12) && s!.began.difference(cut) < const Duration(hours: 13), isTrue,
        reason: 'its page began at ${cut.toUtc()}; serve.sh ran from ${s!.began.toUtc()} to ${s!.up.toUtc()}');
  }, skip: realServerSkip);

  test("the app's fixtures are the real server's shapes: every field, every type, nothing invented", () async {
    final api = apiEndpoints();
    final real = byEndpoint({
      ...l!.routes,
      // What the server answered the app's own sends in the day.
      for (final x in l!.api.sends)
        if (x.status == 200 && x.response is Json) '${x.method} ${x.path}': x.response,
    }, api);
    final fixture = <String, Map<String, Set<String>>>{};
    for (final f in [fixtures(), fixtures(empty: true)]) {
      byEndpoint(f, api).forEach((k, v) => merge(fixture[k] ??= {}, v));
    }
    // The stream's events, by type: the ones the fixtures show (thread events, the Omi's).
    final fixtureEvents = [...(fixtures()['GET /v1/thread'] as Json)['events'] as List, omiLive];
    final types = {for (final e in fixtureEvents) (e as Map)['type']};
    final problems = <String>[
      for (final t in types)
        if (!l!.events.any((e) => e['type'] == t)) 'events: the fixtures have a $t event, which the server never sent',
      ...drift('events', shapes(fixtureEvents), shapes([for (final e in l!.events) if (types.contains(e['type'])) e])),
      for (final k in fixture.keys)
        if (!real.containsKey(k)) ...[if (!pending.containsKey(k)) '$k: the fixtures answer it, the day never read it from the server'] else ...drift(k, fixture[k]!, real[k]!),
    ];
    expect(problems, isEmpty, reason: problems.join('\n'));
  }, skip: realServerSkip);

  // serve.sh lays a root without the browser: the real server says its sign-in cannot open.
  test("the texts card's sign_in is the box's browser: false on a root without one", () {
    final cards = ((l!.routes['GET /v1/setup'] as Json)['cards'] as List).cast<Json>();
    expect(cards.singleWhere((c) => c['id'] == 'texts')['sign_in'], false);
  }, skip: realServerSkip);

  // Every screen over the server's own answers: it reads them without an error, opened
  // all the way, and shows what they hold.
  for (final name in screens.keys) {
    testWidgets('$name: drawn from the real answers', (t) async {
      phone(t);
      final m = await model(FakeApi(l!.routes));
      realScreens(l!)[name]!.$2?.call(m);
      await t.pumpWidget(host(m, realScreens(l!)[name]!.$1(), tuned: still));
      await t.pumpAndSettle();
      await expandAll(t);
      final words = <String>{};
      void collect(Object? v) => v is Map
          ? v.values.forEach(collect)
          : v is List
              ? v.forEach(collect)
              : v is String && v.length > 3
                  ? words.add(v)
                  : null;
      collect(l!.routes);
      collect(l!.events);
      final shown = [for (final w in t.widgetList<Text>(find.byType(Text))) w.data ?? ''];
      if (name != 'Pair' && name != 'Browser') {
        expect(shown.where((s) => words.any((w) => s.contains(w) || w.contains(s) && s.length > 3)), isNotEmpty,
            reason: '$name shows nothing the server answered: $shown');
      }
      if (name == 'Journal: taps') {
        expect(find.byType(StretchPlayer), findsWidgets, reason: "an open tap plays the stretch it was made in, from the server's answer");
      }
    }, skip: realServerSkip != null);
  }
}
