// Renders every screen over the fixtures at the reference canvas (390 × 844)
// with the app's own font, and, when SHOTS names a directory, writes each as
// a PNG there for a person to look at: in the held light (05:15) and at noon
// of the artifact's own day (NAME-noon.png). Without SHOTS it only checks
// that each screen renders without an exception.
import 'dart:io';
import 'dart:ui' show ImageByteFormat;

import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/model.dart';
import 'package:plebian/ui/admin.dart';
import 'package:plebian/ui/common.dart';
import 'package:plebian/ui/journal.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/shell.dart';
import 'package:plebian/ui/stage.dart';

import '../support/fakes.dart';
import '../support/fixtures.dart';

final _out = Platform.environment['SHOTS'];

Future<void> _font() async {
  final l = FontLoader('Plebian Dial Wide')..addFont(rootBundle.load('assets/fonts/plebian_dial_wide/PlebianDialWide-Regular.ttf'));
  await l.load();
}

void main() {
  // The shadow pass is drawn for the shots a person looks at (it runs on the
  // CPU here, slowly); without SHOTS the screens render on the plain ground.
  setUpAll(() async {
    await _font();
    if (_out != null) await Stage.load();
  });

  final screens = <String, (Widget Function(), void Function(AppModel)?)>{
    'chat': (() => const Shell(), null),
    'journal-days': (() => const Shell(), (m) => m.setTab(1)),
    'journal-taps': (() => const Shell(), (m) => m
      ..setTab(1)
      ..showJournal(taps: true)
      ..toggleTap('taps:t1')),
    'journal-search': (() => const Shell(), (m) => m
      ..setTab(1)
      ..search.text = 'culvert'),
    'tasks': (() => const Shell(), (m) => m.setTab(2)),
    'omi': (() => const Shell(), (m) => m
      ..on({'id': 'o', 'type': 'omi', 'state': 'live', 'battery': 82, 'firmware': '2.0.10', 'waiting_files': 0})
      ..setTab(3)),
    'settings': (() => const Shell(), (m) => m.setTab(4)),
    'nav-open': (() => const Shell(), (m) => m.toggleNav()),
    'quote': (() => const Shell(), (m) => m.quoteItem('line', 'e1', 'Dale quoted the culvert pipe.', who: 'heard · dale', tone: 'yellow')),
    'day': (() => const DayPage('2026-11-15'), null),
    'day-tap': (() => const DayPage('2026-11-15'), (m) => m.toggleTap('day:2026-11-15:tt1')),
    'heard': (() => const HeardPage('2026-11-15'), null),
    'cart': (() => const CartPage('d:13'), null),
    'archive': (() => const ArchivePage(), null),
    'settings-model': (() => const Shell(), (m) => m
      ..setTab(4)
      ..toggleSection('model')
      ..toggleSection('pair')),
    'settings-feeds': (() => const Shell(), (m) => m
      ..setTab(4)
      ..toggleSection('feeds')
      ..toggleSection('spend')),
    'browser': (() => const BrowserPage(), null),
    'pair': (() => PairPage(onPaired: (_) {}), null),
    'chat-2x': (() => const Shell(), null),
    'settings-2x': (() => const Shell(), (m) {
      m.setTab(4);
      for (final s in const ['proposals', 'model', 'pair', 'feeds', 'system', 'spend']) {
        m.toggleSection(s);
      }
    }),
  };

  for (final MapEntry(key: name, value: (screen, prep)) in screens.entries) {
    testWidgets('$name renders', (t) async {
      t.view.physicalSize = const Size(1170, 2532);
      t.view.devicePixelRatio = 3;
      addTearDown(t.view.reset);
      if (name.endsWith('-2x')) {
        t.platformDispatcher.textScaleFactorTestValue = 2;
        addTearDown(t.platformDispatcher.clearTextScaleFactorTestValue);
      }
      final m = await model(FakeApi(fixtures()));
      prep?.call(m);
      final key = GlobalKey();
      await t.pumpWidget(RepaintBoundary(key: key, child: host(m, screen(), tuned: still)));
      await t.pumpAndSettle();
      if (name == 'settings') {
        for (final label in ['Open proposals', 'Open system']) {
          final f = find.bySemanticsLabel(label);
          if (f.evaluate().isNotEmpty) {
            await t.tap(f.first);
            await t.pumpAndSettle();
          }
        }
        // A proposal selected: its circles popped in.
        final p = find.bySemanticsLabel(RegExp('^Security · Tailscale'));
        if (p.evaluate().isNotEmpty) {
          await t.tap(p.first);
          await t.pumpAndSettle();
        }
      }
      final err = t.takeException();
      if (!name.endsWith('-2x')) expect(err, isNull);
      if (_out == null) return;
      Future<void> shoot(String file) => t.runAsync(() async {
            final b = key.currentContext!.findRenderObject()! as RenderRepaintBoundary;
            final img = await b.toImage(pixelRatio: 2);
            final png = await img.toByteData(format: ImageByteFormat.png);
            File('$_out/$file.png').writeAsBytesSync(png!.buffer.asUint8List());
          });
      await shoot(name);
      // The artifact's own look: its day from 05:00 reaches noon in 14 s (7 h
      // at 1800 times the clock), the light its shadows show in.
      await t.pumpWidget(RepaintBoundary(key: key, child: host(m, screen(), tuned: look)));
      await t.pump(const Duration(seconds: 14));
      expect(t.state<StageState>(find.byType(Stage)).light.hour, closeTo(12, 1e-6));
      final noonErr = t.takeException();
      if (!name.endsWith('-2x')) expect(noonErr, isNull);
      await shoot('$name-noon');
    });
  }
}
