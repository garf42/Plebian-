// n.app D8 kill test: a light frozen at the moment the app opened. The scene
// ticks as the Look says: with the clock every 30 s (the reference's
// interval), and every frame while the day cycles; with neither, nothing
// redraws between ticks. n.app D42–D44: the day cycles as the reference's
// frame() runs it (a day in 48 s from 05:00, starting again when the cycle is
// turned on), asks for no frame while the app is off screen, and each frame
// redraws only what the reference's draw() redraws: the light of the faces,
// slabs and floor and the shadow pass, no widget built and nothing laid out.
import 'dart:ui' as ui;

import 'package:flutter/foundation.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/light.dart';
import 'package:plebian/ui/motion.dart';
import 'package:plebian/ui/parts.dart';
import 'package:plebian/ui/shape.dart';
import 'package:plebian/ui/shell.dart';
import 'package:plebian/ui/stage.dart';

import '../support/fakes.dart';
import '../support/floor.dart';

Widget staged(Widget screen, Look tuned) => MaterialApp(
      theme: theme(),
      builder: (context, child) => Stage(scene: Scene(), tuned: tuned, child: child!),
      home: screen,
    );

void main() {
  testWidgets('the tuned scene keeps its light between ticks and takes the clock every 30 s', (t) async {
    phone(t);
    final m = await model(FakeApi());
    await t.pumpWidget(host(m, const Shell(), tuned: still));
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
    await t.pumpWidget(staged(const SizedBox.expand(), look));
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

  testWidgets('the day cycles as the reference\'s: a day in 48 s from 05:00, again from 05:00 when the cycle is turned on', (t) async {
    phone(t);
    await t.pumpWidget(staged(const SizedBox.expand(), look));
    final st = t.state<StageState>(find.byType(Stage));
    expect(st.light.hour, closeTo(5, 1e-9), reason: 'the stage starts the day at 05:00');
    await t.pump(const Duration(seconds: 10));
    expect(st.light.hour, closeTo(5 + 10 * 1800 / 3600, 1e-9), reason: '1800 times the clock');
    await t.pump(const Duration(seconds: 38));
    expect(st.light.hour, closeTo(5, 1e-9), reason: 'a day in 48 s');
    await t.pump(const Duration(seconds: 10));
    await t.pumpWidget(staged(const SizedBox.expand(), const Look(cycleDay: false)));
    expect(st.light.hour, closeTo(5.25, 1e-9), reason: 'held, the light stands at the hour');
    await t.pump();
    expect(t.binding.hasScheduledFrame, isFalse, reason: 'held, the stage asks for no further frame');
    await t.pumpWidget(staged(const SizedBox.expand(), look));
    await t.pump(const Duration(seconds: 2));
    expect(st.light.hour, closeTo(5 + 2 * 1800 / 3600, 1e-9), reason: 'turned on again, the day starts again at 05:00');
  });

  testWidgets('turned on after the boxes moved with it held, the day still starts at 05:00', (t) async {
    // The boxes' arrival runs the stage's ticker and stops it; the cycle's
    // own run then starts the ticker anew, and the day counts that run alone.
    phone(t);
    final m = await model(FakeApi());
    await t.pumpWidget(host(m, const Shell(), tuned: still));
    await t.pumpAndSettle();
    m.setTab(4);
    await t.pumpAndSettle();
    expect(t.binding.transientCallbackCount, 0, reason: 'the page change has come to rest and the ticker stopped');
    await t.pumpWidget(host(m, const Shell()));
    // 7 h of the day at 1800 times the clock.
    await t.pump(const Duration(seconds: 14));
    expect(t.state<StageState>(find.byType(Stage)).light.hour, closeTo(12, 1e-9), reason: 'the day counts the cycle\'s own run, none of the boxes\' before it');
  });

  testWidgets('while the app is off screen the cycling stage asks for no frame', (t) async {
    phone(t);
    await t.pumpWidget(staged(const SizedBox.expand(), look));
    await t.pump(const Duration(milliseconds: 16));
    expect(t.binding.hasScheduledFrame, isTrue);
    t.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    t.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
    t.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
    await t.pump(const Duration(milliseconds: 16));
    expect(t.binding.hasScheduledFrame, isFalse, reason: 'paused, nothing asks for a frame');
    t.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
    t.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    t.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    expect(t.binding.hasScheduledFrame, isTrue, reason: 'back on screen, the day goes on');
  });

  testWidgets('a cycling frame relights the floor, the shadow pass aside, and a slab\'s paint follows the light with its glow as it was', (t) async {
    phone(t);
    expect(Stage.program, isNull, reason: 'no shadow pass: the ground is the lit floor alone');
    final m = await model(FakeApi());
    final key = GlobalKey();
    await t.pumpWidget(RepaintBoundary(key: key, child: host(m, const Shell())));
    await t.pump();
    final st = t.state<StageState>(find.byType(Stage));
    List<int> rgb(Color c) => [for (final v in [c.r, c.g, c.b]) (v * 255).round()];
    bool near(List<int> a, List<int> b) => [0, 1, 2].every((k) => (a[k] - b[k]).abs() <= lsb);
    final dawn = rgb(st.light.floor);
    // 7 h of the day at 1800 times the clock.
    await t.pump(const Duration(seconds: 14));
    final noon = rgb(st.light.floor);
    expect(near(dawn, noon), isFalse, reason: 'the floor at noon is not the floor at dawn');
    final (w, px) = (await t.runAsync(() async {
      final img = await (t.renderObject(find.byKey(key)) as RenderRepaintBoundary).toImage();
      return (img.width, (await img.toByteData(format: ui.ImageByteFormat.rawRgba))!.buffer.asUint8List());
    }))!;
    final boxes = [
      for (final g in st.scene.glass) if (g.mounted && g.rect != null) g.rect!,
      for (final s in st.scene.slabs) if (s.rect != null) s.rect!,
    ];
    var shows = 0, stale = 0;
    for (var i = 0; i < px.length ~/ 4; i++) {
      if (boxes.any((r) => r.contains(Offset(i % w + .5, i ~/ w + .5)))) continue;
      final p = px.sublist(4 * i, 4 * i + 3);
      if (near(p, noon)) shows++;
      if (near(p, dawn)) stale++;
    }
    // ignore: avoid_print
    print('floor not under a box: $shows pixels in the light of 12:00, $stale in the light of 05:00');
    expect(shows, greaterThan(0), reason: 'the frame shows the floor of its light');
    expect(stale, 0, reason: 'no floor is left in the light it was first drawn in');
    // A slab whose glow stays as it was repaints when the light moves.
    final light = ValueNotifier(st.light), lit = ValueNotifier(<Glow>[]);
    var repaints = 0;
    SlabPaint(light, lit: lit).addListener(() => repaints++);
    light.value = Light.at(DateTime.utc(2026, 11, 30, 12), still, const Size(390, 844));
    expect(repaints, 1, reason: 'the slab\'s gradient is the light\'s');
  });

  // Last: it loads the shader, and every frame after draws the shadow pass.
  testWidgets('a cycling frame draws the light and the shadow pass once, builds no widget and lays nothing out', (t) async {
    phone(t);
    final m = await model(FakeApi());
    await t.pumpWidget(host(m, const Shell()));
    final st = t.state<StageState>(find.byType(Stage));
    // The boxes come in and come to rest (the faces are lit at rest, as the
    // reference's draw(still)); then the shader loads.
    for (var i = 0; i < 600; i++) {
      final g = st.glowPasses;
      await t.pump(const Duration(milliseconds: 16));
      if (st.glowPasses > g && !World.moving([for (final g in st.scene.glass) if (g.moves) g.body])) break;
    }
    await t.runAsync(() => Stage.load());
    expect(Stage.program, isNotNull, reason: 'the shader loads');
    await t.pump(const Duration(milliseconds: 16));
    // Each pass of the timeline names what it built, laid out or painted.
    Future<Map<String, int>> frames(int n, {bool built = false, bool laid = false, bool painted = false}) async {
      debugProfileBuildsEnabled = built;
      debugProfileLayoutsEnabled = laid;
      debugProfilePaintsEnabled = painted;
      FlutterTimeline.debugCollectionEnabled = true;
      FlutterTimeline.debugReset();
      for (var i = 0; i < n; i++) {
        await t.pump(const Duration(milliseconds: 16));
      }
      final got = FlutterTimeline.debugCollect();
      FlutterTimeline.debugCollectionEnabled = false;
      debugProfileBuildsEnabled = debugProfileLayoutsEnabled = debugProfilePaintsEnabled = false;
      // The frame's phases are named in capitals; semantics is its own pass.
      return {for (final b in got.aggregatedBlocks) if (!RegExp(r'^[A-Z_ ]+( \(root\))?$').hasMatch(b.name) && !b.name.startsWith('Semantics.')) b.name: b.count};
    }

    final g0 = st.glowPasses, s0 = st.shadowPasses;
    final hour = st.light.hour;
    final built = await frames(2, built: true), laid = await frames(1, laid: true), painted = await frames(1, painted: true);
    final paints = painted.values.fold(0, (a, b) => a + b);
    // ignore: avoid_print
    print('per cycling frame: ${st.glowPasses - g0} light passes and ${st.shadowPasses - s0} shadow passes in 4 frames; built $built; laid out $laid; painted $paints render objects');
    expect(st.light.hour, greaterThan(hour), reason: 'the day went on');
    expect(st.glowPasses - g0, 4, reason: 'the faces and slabs are lit once a frame');
    expect(st.shadowPasses - s0, 4, reason: 'the floor\'s shadow pass is drawn once a frame');
    expect(built, isEmpty, reason: 'the light reaches the paint without a build');
    expect(laid, isEmpty, reason: 'the light moves nothing');
  }, timeout: const Timeout(Duration(minutes: 5)));
}
