// The app's screens, each with what puts it on view; the widget tests share it.
import 'package:material_ui/material_ui.dart';
import 'package:plebian/model.dart';
import 'package:plebian/ui/admin.dart';
import 'package:plebian/ui/common.dart';
import 'package:plebian/ui/journal.dart';
import 'package:plebian/ui/shell.dart';

typedef Screen = (Widget Function(), void Function(AppModel)?);

final omiLive = {
  'id': 'o1', 'at': '2026-11-15T14:00:00-05:00', 'type': 'omi', 'state': 'live', 'connected': true,
  'battery': 82, 'firmware': '2.0.10', 'clock_offset_ms': 0, 'waiting_files': 0,
};

final Map<String, Screen> screens = {
  'Chat': (() => const Shell(), null),
  'Journal: days': (() => const Shell(), (m) => m.setTab(1)),
  'Journal: taps': (() => const Shell(), (m) => m
    ..setTab(1)
    ..showJournal(taps: true)),
  'Journal: search': (() => const Shell(), (m) => m
    ..setTab(1)
    ..search.text = 'culvert'),
  'Tasks': (() => const Shell(), (m) => m.setTab(2)),
  'Omi': (() => const Shell(), (m) => m
    ..on(omiLive)
    ..setTab(3)),
  'Settings': (() => const Shell(), (m) => m.setTab(4)),
  'Settings, open': (() => const Shell(), (m) {
    m.setTab(4);
    for (final s in const ['proposals', 'model', 'pair', 'feeds', 'system', 'spend']) {
      m.toggleSection(s);
    }
  }),
  'Day page': (() => const DayPage('2026-11-15'), null),
  'Heard': (() => const HeardPage('2026-11-15'), null),
  'Cart': (() => const CartPage('d:13'), null),
  'Archive': (() => const ArchivePage(), null),
  'Pair': (() => PairPage(onPaired: (_) {}), null),
  'Browser': (() => const BrowserPage(), null),
};
