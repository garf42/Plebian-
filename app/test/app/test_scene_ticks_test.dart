// n.app D8 kill test: a light frozen at the moment the app opened. The scene
// ticks as the Look says: with the clock every 30 s (the reference's
// interval), and every frame while the day cycles; with neither, nothing
// redraws between ticks.
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/shape.dart';
import 'package:plebian/ui/shell.dart';
import 'package:plebian/ui/stage.dart';

import '../support/fakes.dart';

Widget staged(Widget screen, Look tuned) => MaterialApp(
      theme: theme(),
      builder: (context, child) => Stage(scene: Scene(), tuned: tuned, child: child!),
      home: screen,
    );

void main() {
  testWidgets('the tuned scene keeps its light between ticks and takes the clock every 30 s', (t) async {
    phone(t);
    final m = await model(FakeApi());
    await t.pumpWidget(host(m, const Shell()));
    await t.pumpAndSettle();
    final st = t.state<StageState>(find.byType(Stage));
    final first = st.light;
    await t.pump(const Duration(seconds: 29));
    expect(identical(st.light, first), isTrue, reason: 'nothing redraws between ticks');
    expect(t.binding.hasScheduledFrame, isFalse, reason: 'an idle scene asks for no frames');
    await t.pump(const Duration(seconds: 1));
    await t.pump();
    expect(identical(st.light, first), isFalse, reason: 'the clock is read every 30 s');
  });

  testWidgets('with the day cycle on, the sun moves every frame', (t) async {
    phone(t);
    await t.pumpWidget(staged(const SizedBox.expand(), const Look(dayCycle: true)));
    final st = t.state<StageState>(find.byType(Stage));
    final suns = <(double, double, double)>[];
    for (var i = 0; i < 4; i++) {
      await t.pump(const Duration(milliseconds: 16));
      suns.add(st.light.sun);
    }
    for (var i = 1; i < suns.length; i++) {
      expect(suns[i], isNot(suns[i - 1]), reason: 'frame $i: the day goes on');
    }
    expect(t.binding.hasScheduledFrame, isTrue, reason: 'the cycle asks for the next frame');
  });
}
