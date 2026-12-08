// n.app D39–D41, D45 and D50 kill test: shadows the owner never sees. At the artifact's own
// look (the day cycle on, from 05:00) the chat screen's day reaches noon, the
// reference's daylight, 14 s after the app opens (a day in 48 s), and its
// floor then carries the coloured shadows the artifact's WebGL shows at that
// hour (reference/webgl/h12.png, tinted past the OKLab JND: floor.dart).
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/ui/kit.dart';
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
    // The stage's own light is the capture's day's: the suite's clock is
    // pinned to it (flutter_test_config.dart) and the stage reads that clock.
    final view = t.view.physicalSize / t.view.devicePixelRatio;
    expect(st.light.altitude, Light.at(captureDay, look, view, cycle: const Duration(seconds: 14)).altitude, reason: 'the floor is read under the sun of the capture\'s day');
    // That sun stands where the artifact's own did at this instant: its WebGL
    // capture's height for hour 12 of the same day (webgl.json; both in UTC).
    final webgl = jsonDecode(File('test/app/reference/webgl/webgl.json').readAsStringSync()) as Map<String, dynamic>;
    final shot = (webgl['shots'] as List).cast<Map<String, dynamic>>().singleWhere((s) => s['hour'] == 12);
    expect('(h ${st.light.altitude.toStringAsFixed(1)})', isIn(shot['regime'] as String), reason: 'the cycling day\'s noon sun stands where the artifact\'s capture says');
    // And the pass the floor is read from was drawn in that light: its
    // uniforms are the stage's light's, for the towers standing now.
    final drawn = st.shadowFrameDrawn!;
    expect(drawn.uniforms, shadowFrame(st.light, view, drawn.top, st.shadowTowers()).uniforms, reason: 'the shadow pass read is drawn in the stage\'s own light');
    expect(dawn.hour, closeTo(5, 1e-6), reason: 'the day starts at 05:00');
    expect(noon.hour, closeTo(12, 1e-6), reason: 'a day in 48 s');
    expect(st.shadowTowers(), isNotEmpty, reason: 'the chat screen stands boxes on the floor');
    expect(noon.offPlain, greaterThan(0), reason: 'the floor at noon is not plain');
    expect(noon.tinted, greaterThan(0), reason: 'the floor at noon carries the shadows\' tint');
    expect(noon.frameOff, greaterThan(0), reason: 'the frame shows them');
    expect(noon.frameTinted, greaterThan(0), reason: 'the frame shows the shadows\' tint as drawn');
  }, timeout: const Timeout(Duration(minutes: 5)));
}
