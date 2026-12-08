// n.app D39–D41 kill test: shadows the owner never sees. At the artifact's own
// look (the day cycle on, from 05:00) the chat screen's day reaches noon, the
// reference's daylight, 14 s after the app opens (a day in 48 s), and its
// floor then carries the coloured shadows the artifact's WebGL shows at that
// hour (reference/webgl/h12.png, tinted past the OKLab JND: floor.dart).
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/ui/light.dart';
import 'package:plebian/ui/shape.dart';
import 'package:plebian/ui/shell.dart';
import 'package:plebian/ui/stage.dart';

import '../support/fakes.dart';
import '../support/floor.dart';

void main() {
  testWidgets('at the artifact\'s look the day reaches noon and the floor carries the shadows\' tint', (t) async {
    phone(t);
    await t.runAsync(() => Stage.load());
    expect(Stage.program, isNotNull, reason: 'the shader loads');
    final m = await model(FakeApi());
    final scene = Scene();
    final key = GlobalKey();
    await t.pumpWidget(RepaintBoundary(key: key, child: host(m, const Shell(), scene: scene)));
    await t.pump();
    final st = t.state<StageState>(find.byType(Stage));
    // The floor, and at noon the frame as the test's rasteriser composites it.
    Future<FloorReading> read({bool frame = false}) async => readFloor(st, (img) => t.runAsync<ByteData?>(() => img.toByteData(format: ui.ImageByteFormat.rawRgba)),
        frame: frame ? await t.runAsync(() => (t.renderObject(find.byKey(key)) as RenderRepaintBoundary).toImage()) : null);
    final dawn = await read();
    // 7 h of the day at 1800 times the clock.
    await t.pump(const Duration(seconds: 14));
    final noon = await read(frame: true);
    for (final r in [dawn, noon]) {
      // ignore: avoid_print
      print('floor at ${r.hour.toStringAsFixed(3)} h: ${r.pixels} pixels, ${r.offPlain} off the plain floor, ${r.seen} past the OKLab JND, ${r.tinted} tinted past it, largest deltaEOK ${r.maxDE.toStringAsFixed(4)}; the frame shows ${r.frameShows} as drawn, ${r.frameOff} off the plain floor, ${r.frameTinted} tinted past the JND');
    }
    expect(Light.clock(), captureDay, reason: 'the floor is read on the capture\'s day (flutter_test_config.dart)');
    expect(dawn.hour, closeTo(5, 1e-6), reason: 'the day starts at 05:00');
    expect(noon.hour, closeTo(12, 1e-6), reason: 'a day in 48 s');
    expect(st.shadowTowers(), isNotEmpty, reason: 'the chat screen stands boxes on the floor');
    expect(noon.offPlain, greaterThan(0), reason: 'the floor at noon is not plain');
    expect(noon.tinted, greaterThan(0), reason: 'the floor at noon carries the shadows\' tint');
    expect(noon.frameOff, greaterThan(0), reason: 'the frame shows them');
    expect(noon.frameTinted, greaterThan(0), reason: 'the frame shows the shadows\' tint as drawn');
  }, timeout: const Timeout(Duration(minutes: 5)));
}
