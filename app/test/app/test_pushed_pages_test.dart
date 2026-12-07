// PL (docs/plebian.md, Pushed pages): a day, the heard day, a cart, the archive and
// the browser's live view are pushed over the page they open from. Each is drawn
// under the app's own tree (PlebianApp, as main.dart runs it), never a blank page.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/main.dart';
import 'package:plebian/model.dart';
import 'package:plebian/services.dart';
import 'package:plebian/strings.dart';
import 'package:plebian/ui/admin.dart';
import 'package:plebian/ui/common.dart';
import 'package:plebian/ui/journal.dart';
import 'package:plebian/ui/kit.dart';

import '../support/expand.dart';
import '../support/fakes.dart';
import '../support/fixtures.dart';
import '../support/mem_transport.dart';

/// The services the app boots with, the test's own, over [api].
Boot _boot(Vault vault, FakeApi api) => Boot(
      vault: vault,
      signer: FakeSigner(),
      dir: () async => Directory.systemTemp.createTempSync('plebian'),
      notifier: FakeNotifier(),
      player: FakePlayer(),
      apiFor: (_, _) => api,
      scan: () => Stream.value(('AA:BB', 'Omi')),
      radio: (_) => MemTransport(firmware: '1.0.0'),
      service: () async {},
    );

/// The app as the phone runs it, paired, over [api].
Future<AppModel> _app(WidgetTester t, FakeApi api) async {
  phone(t);
  AppModel? m;
  final vault = MemoryVault();
  await vault.write('server', 'http://127.0.0.1:1');
  await vault.write('token', 't');
  final boot = _boot(vault, api);
  await t.runAsync(() async {
    await t.pumpWidget(PlebianApp(boot: boot, onOpen: (x) async => m = x, tuned: still));
    while (m == null) {
      await Future<void>.delayed(Duration.zero);
    }
  });
  await t.pumpAndSettle();
  return m!;
}

Finder _act(bool Function(String) label) => find.byWidgetPredicate((w) => w is Act && label(w.label));

/// Opens the page [control] pushes and checks it was drawn.
Future<void> _opens(WidgetTester t, Finder control, Type page) async {
  expect(control, findsOneWidget);
  (t.widget(control) as Act).onTap();
  await t.pumpAndSettle();
  expect(t.takeException(), isNull);
  expect(find.byType(ErrorWidget), findsNothing);
  expect(find.byType(page), findsOneWidget);
}

void main() {
  // n.app D39: main() builds PlebianApp with no look of its own, and Stage
  // and root() take the look they are given, so this default lights the app.
  test('the app as main() builds it is lit by the design reference\'s own look', () {
    expect(identical(PlebianApp(boot: _boot(MemoryVault(), FakeApi())).tuned, look), isTrue);
  });

  testWidgets('a day opened from Journal draws its page, and its heard day', (t) async {
    final api = FakeApi();
    final m = await _app(t, api);
    m.setTab(AppModel.journalPage);
    await t.pumpAndSettle();
    await _opens(t, find.descendant(of: find.byWidgetPredicate((w) => w is DayRow && w.date == '2026-11-15'), matching: find.byType(Act)), DayPage);
    expect(api.reads, contains('/v1/days/2026-11-15'));
    await _opens(t, _act((l) => l.startsWith(S.heardTitle)), HeardPage);
  });

  testWidgets("chat's held order opens its cart, and its browser step the live view", (t) async {
    await _app(t, FakeApi());
    await _opens(t, _act((l) => l.startsWith('${S.open}: ')), CartPage);
    Navigator.of(t.element(find.byType(CartPage))).pop();
    await t.pumpAndSettle();
    await _opens(t, _act((l) => l.startsWith('${S.open} ${S.browser}: ')), BrowserPage);
  });

  testWidgets('the archive opens from This week', (t) async {
    final m = await _app(t, FakeApi());
    m
      ..setTab(AppModel.settingsPage)
      ..toggleSection('proposals');
    await t.pumpAndSettle();
    await _opens(t, _act((l) => l.startsWith(S.archive)), ArchivePage);
  });

  testWidgets("the Google circle opens the sign-in's live view", (t) async {
    final routes = fixtures();
    for (final c in (routes['GET /v1/setup'] as Map)['cards'] as List) {
      if ((c as Map)['id'] == 'texts') c['status'] = 'not connected';
    }
    final api = FakeApi(routes);
    final m = await _app(t, api);
    m
      ..setTab(AppModel.settingsPage)
      ..toggleSection('feeds');
    await t.pumpAndSettle();
    await expandAll(t);
    await _opens(t, _act((l) => l == '${S.connect} ${S.texts.toLowerCase()}'), BrowserPage);
    expect(api.sockQueries['/v1/browser/live'], {'sign_in': 'texts'});
  });
}
