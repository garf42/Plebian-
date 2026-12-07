// n.app D2 kill test: nothing in the conversation sends fixed words. Pressing
// any draft, question, claim, heard line, tap or line only quotes it into
// the composer, in its own colour; the one message that goes out is the owner's own typing.
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/model.dart';
import 'package:plebian/strings.dart';
import 'package:plebian/ui/kit.dart';

import '../support/expand.dart';
import '../support/fakes.dart';
import '../support/screens.dart';

final conversation = {for (final k in const ['Chat', 'Cart', 'Tasks', 'Journal: taps', 'Journal: search', 'Day page', 'Heard', 'Archive']) k: screens[k]!};

Future<(FakeApi, AppModel)> mount(WidgetTester t, Screen s) async {
  phone(t);
  final api = FakeApi();
  final m = await model(api);
  s.$2?.call(m);
  await t.pumpWidget(const SizedBox());
  await t.pumpWidget(host(m, s.$1(), tuned: still));
  await t.pumpAndSettle();
  await expandAll(t);
  return (api, m);
}

void main() {
  for (final MapEntry(key: name, value: screen) in conversation.entries) {
    testWidgets('$name: no control sends words the owner did not type', (t) async {
      var (_, _) = await mount(t, screen);
      final n = find.byType(Act).evaluate().length;
      for (var i = 0; i < n; i++) {
        final (api, m) = await mount(t, screen);
        final act = t.widget<Act>(find.byType(Act).at(i));
        act.onTap();
        await t.pumpAndSettle();
        expect(api.sent('/v1/messages'), isEmpty, reason: '$name: "${act.label}" sent a message the owner did not type');
        expect(m.link.outbox.items.where((e) => e['path'] == '/v1/messages'), isEmpty,
            reason: '$name: "${act.label}" queued a message the owner did not type');
        expect(m.composer.text, isEmpty, reason: '$name: "${act.label}" put words in the owner\'s mouth');
      }
    });
  }

  testWidgets('no reply buttons: drafts and questions carry no yes, no, send or approve', (t) async {
    await mount(t, conversation['Chat']!);
    final canned = RegExp(r'^(yes|no|ok|okay|send|approve|decline|confirm|cancel|reply)$', caseSensitive: false);
    for (final act in t.widgetList<Act>(find.byType(Act))) {
      expect(canned.hasMatch(act.label) && act.label != S.send, isFalse, reason: 'a canned reply "${act.label}"');
    }
    expect(find.bySemanticsLabel(S.send), findsOneWidget, reason: 'one Send: the composer\'s');
  });

  testWidgets('a quoted draft goes out with the owner\'s own words and the quote', (t) async {
    final (api, m) = await mount(t, conversation['Chat']!);
    t.widget<Act>(find.byWidgetPredicate((w) => w is Act && w.label.startsWith('${S.draft}${S.dot}mail.send'))).onTap();
    await t.pumpAndSettle();
    expect(m.quote?.kind, 'draft');
    await t.enterText(find.byType(TextField), 'send it but say thirty foot');
    t.widget<Act>(find.byWidgetPredicate((w) => w is Act && w.label == S.send)).onTap();
    await t.pumpAndSettle();
    final sent = api.sent('/v1/messages').single.body as Map;
    expect(sent['text'], 'send it but say thirty foot');
    expect(sent['quote'], containsPair('kind', 'draft'));
    expect(sent['quote'], containsPair('id', '12'));
    expect(sent['quote'], containsPair('text', 'To: dale@example.com\nSubject: culvert\n\nTwenty foot, please.'), reason: 'carried as the owner saw it');
    expect(sent['quote'], containsPair('tone', Kind.yellow.name));
  });
}
