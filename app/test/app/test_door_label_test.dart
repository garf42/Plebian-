// n.app D53 kill test: an owner message whose row or event carries `via: "door"` names its source
// on its STAMP line after the time (conventions: `07:02 · CLAUDE`, the style a tap's line
// names how it was made in), in the thread and on the day page; a message typed on the
// phone, and the agent's answers to a door message, carry none.
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/strings.dart';
import 'package:plebian/ui/journal.dart';
import 'package:plebian/ui/parts.dart';
import 'package:plebian/ui/shell.dart';

import '../support/fakes.dart';

/// Each message drawn, by its words: whether its STAMP line names Claude, as built and as drawn.
Map<String, bool> labelled(WidgetTester t) => {
      for (final w in t.widgetList<Message>(find.byType(Message, skipOffstage: false)))
        w.text: w.stamp.endsWith('${S.dot}${S.claude}') &&
            find.text(w.stamp.toUpperCase(), skipOffstage: false).evaluate().isNotEmpty,
    };

void main() {
  const door = ['what did dale quote for the culvert pipe'];
  // The agent's answer to the door message carries via too, and stands like any other (PL-01).
  const phoneTyped = ['Three forty, at 2:09.', 'hold them till monday', 'he said fifty', 'Morning. 28 orders wait on your word.'];

  testWidgets('a door message carries the Claude label in the thread and on the day page; a phone message and a reply carry none', (t) async {
    phone(t);
    final m = await model(FakeApi());
    for (final screen in [const Shell(), const DayPage('2026-11-15')]) {
      await t.pumpWidget(const SizedBox());
      await t.pumpWidget(host(m, screen, tuned: still));
      await t.pumpAndSettle();
      final l = labelled(t);
      for (final x in door) {
        expect(l[x], isTrue, reason: '${screen.runtimeType}: "$x" came through the door');
      }
      for (final x in phoneTyped) {
        expect(l[x], isFalse, reason: '${screen.runtimeType}: "$x" did not');
      }
    }

    // A message event from the stream, as it lands.
    m.on({'id': '12', 'at': '2026-11-15T21:00:00-05:00', 'type': 'message', 'from': 'owner', 'text': 'and the gravel?', 'client_msg_id': 'd2', 'via': 'door'});
    m.on({'id': '13', 'at': '2026-11-15T21:01:00-05:00', 'type': 'message', 'from': 'owner', 'text': 'typed on the phone', 'client_msg_id': 'c9'});
    await t.pumpWidget(const SizedBox());
    await t.pumpWidget(host(m, const Shell(), tuned: still));
    await t.pumpAndSettle();
    expect(labelled(t)['and the gravel?'], isTrue);
    expect(labelled(t)['typed on the phone'], isFalse);
  });
}
