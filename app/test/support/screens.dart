// The app's screens, each with what puts it on view; the widget tests share it.
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/model.dart';
import 'package:plebian/strings.dart';
import 'package:plebian/ui/admin.dart';
import 'package:plebian/ui/journal.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/shell.dart';

import 'fakes.dart';
import 'fixtures.dart';
import 'mem_smp.dart';
import 'mem_transport.dart';

typedef Screen = (Widget Function(), void Function(AppModel)?);

/// Settings with the Claude card open, the server's door card as [door] gives it.
void claude(AppModel m, Map<String, Object?> door) {
  setDoor(m.api as FakeApi, door);
  m
    ..setTab(4)
    ..toggleSection('claude');
}

/// What puts a screen on view past its model: the circles pressed once it is drawn.
final Map<String, Future<void> Function(WidgetTester)> onView = {
  // The door opened from the card: the token its answer carries is on screen.
  'Claude: just connected': (t) async {
    t.widget<Act>(find.byWidgetPredicate((w) => w is Act && w.label == '${S.connect}: ${S.claude}')).onTap();
    await t.pumpAndSettle();
  },
};

final omiLive = {
  'id': 'o1', 'at': '2026-11-15T14:00:00-05:00', 'type': 'omi', 'state': 'live', 'connected': true,
  'battery': 82, 'charging': null, 'model': 'Omi CV 1', 'firmware': '2.0.10', 'clock_offset_ms': 0, 'waiting_files': 0,
};

final Map<String, Screen> screens = {
  'Chat': (() => const Shell(), null),
  'Nav open': (() => const Shell(), (m) => m.toggleNav()),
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
  'Omi, firmware': (() => const Shell(), (m) {
    // A linked Omi on 2.0.10 (whose storage reads at once), and a release carrying Plebian's build of it.
    final (image, hash) = signedImage('2.0.10', List.generate(6000, (i) => i & 0xFF));
    final (_, stock) = signedImage('2.0.10', List.generate(5000, (i) => i * 5 & 0xFF));
    (m.api as FakeApi)
      ..routes['GET /v1/firmware'] = MemSmp.meta('2.0.10', hash, image.length)
      ..blobs['/v1/firmware/images/0'] = image;
    final t = MemTransport(firmware: '2.0.10');
    MemSmp(t, running: stock, runningVersion: '2.0.10');
    m.link.attachOmi(t);
    m
      ..on(omiLive)
      ..setTab(3);
  }),
  'Settings': (() => const Shell(), (m) => m.setTab(4)),
  'Settings, open': (() => const Shell(), (m) {
    // The box's tailnet key with a finite expiry (a server on the test tailnet sends none).
    final setup = (m.api as FakeApi).routes['GET /v1/setup']! as Map;
    (m.api as FakeApi).routes['GET /v1/setup'] = {
      ...setup,
      'cards': [for (final c in (setup['cards'] as List).cast<Map>()) c['id'] == 'pair' ? {...c, 'box_key_expires': '2027-05-14T09:00:00Z'} : c],
    };
    m.setTab(4);
    for (final s in const ['proposals', 'model', 'pair', 'feeds', 'claude', 'system', 'spend']) {
      m.toggleSection(s);
    }
  }),
  // The Claude card in each state the door card gives it ('Settings, open' has it connected).
  'Claude: not connected': (() => const Shell(), (m) => claude(m, {'status': 'not connected'})),
  'Claude: open, listener down': (() => const Shell(), (m) => claude(m, {'status': 'no funnel', 'url': doorUrl})),
  'Claude: just connected': (() => const Shell(), (m) => claude(m, {'status': 'not connected'})),
  'Day page': (() => const DayPage('2026-11-15'), null),
  'Heard': (() => const HeardPage('2026-11-15'), null),
  'Archive': (() => const ArchivePage(), null),
  'Pair': (() => PairPage(onPaired: (_) {}), null),
};
