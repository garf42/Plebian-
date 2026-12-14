// PL-07: Texts connects by pasted cookies alone (G015): they post as typed, the row sent
// empty asks for the link again, and the feeds row shows the card's status, the emoji to
// tap on the phone included.
import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/strings.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/parts.dart';

import '../support/expand.dart';
import '../support/fakes.dart';
import '../support/fixtures.dart';
import '../support/screens.dart';

void main() {
  testWidgets('pasted cookies post as typed', (t) async {
    phone(t);
    final api = FakeApi();
    final m = await model(api);
    screens['Settings, open']!.$2!(m);
    await t.pumpWidget(host(m, screens['Settings, open']!.$1(), tuned: still));
    await t.pumpAndSettle();
    await expandAll(t);
    final field = t.widget<Field>(find.byWidgetPredicate((w) => w is Field && w.label == S.cookies));
    field.controller!.text = 'SID=a; HSID=b';
    final save = find.byWidgetPredicate((w) => w is Act && w.label == '${S.save} ${S.texts.toLowerCase()}');
    (t.widget(save) as Act).onTap();
    await t.pumpAndSettle();
    expect(api.sent('/v1/setup/texts').single.body, {'cookies': 'SID=a; HSID=b'});
    // Sent with its field empty, the row asks for the link again from the saved cookies:
    // the body the server's TestTextsRepairAgain is sent.
    field.controller!.text = '';
    (t.widget(save) as Act).onTap();
    await t.pumpAndSettle();
    expect(api.sent('/v1/setup/texts').last.body, {'cookies': ''});
  });

  testWidgets("the texts row shows the card's status, its emoji included", (t) async {
    phone(t);
    final routes = fixtures();
    for (final c in (routes['GET /v1/setup'] as Map)['cards'] as List) {
      // The card's status word while Google waits on the tap, and the emoji it carries (api-door).
      if ((c as Map)['id'] == 'texts') {
        c
          ..['status'] = 'emoji'
          ..['emoji'] = '🦊';
      }
    }
    final m = await model(FakeApi(routes));
    screens['Settings, open']!.$2!(m);
    await t.pumpWidget(host(m, screens['Settings, open']!.$1(), tuned: still));
    await t.pumpAndSettle();
    await expandAll(t);
    expect(find.text('EMOJI${S.dot}🦊'), findsOneWidget);
  });
}
