// n.app D39–D41 on a device's own rasteriser: the app's chat screen at the
// artifact's look, its day cycling in real time from 05:00, reaches noon (a
// day in 48 s), and the floor the device draws then is not plain: the shadow
// pass the device rasterised differs from the same pass with no towers, and
// the frame the device composited shows it. It prints what it measured, and a
// line before each read of the device's pixels: app run 47953005620 lost the
// emulator in this test before any line was printed.
import 'dart:ui' as ui;

import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:integration_test/integration_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/ui/light.dart';
import 'package:plebian/ui/shell.dart';
import 'package:plebian/ui/stage.dart';

import '../test/support/fakes.dart';
import '../test/support/floor.dart';

void main() {
  final binding = IntegrationTestWidgetsFlutterBinding.ensureInitialized();

  testWidgets('at noon the device draws the floor with the towers\' shadows', (t) async {
    // Frames come when the test pumps them, at the device's real clock.
    binding.framePolicy = LiveTestWidgetsFlutterBindingFramePolicy.onlyPumps;
    Light.clock = () => captureDay;
    await Stage.load();
    expect(Stage.program, isNotNull, reason: 'the shader loads');
    final m = await model(FakeApi());
    final key = GlobalKey();
    await t.pumpWidget(RepaintBoundary(key: key, child: host(m, const Shell())));
    final st = t.state<StageState>(find.byType(Stage));
    final start = DateTime.now(), passes = st.shadowPasses;
    while (st.light.hour < 12 && DateTime.now().difference(start) < const Duration(seconds: 60)) {
      await t.pump(const Duration(milliseconds: 100));
    }
    final took = DateTime.now().difference(start), drawn = st.shadowPasses - passes;
    // ignore: avoid_print
    print('STAGE LIGHT cycled: hour ${st.light.hour.toStringAsFixed(3)} after ${took.inMilliseconds} ms and $drawn shadow passes; the frame is read next');
    final frame = await (t.renderObject(find.byKey(key)) as RenderRepaintBoundary).toImage();
    var reads = 0;
    final r = await readFloor(st, (img) {
      // ignore: avoid_print
      print('STAGE LIGHT frame ${frame.width} x ${frame.height}; pixel read ${++reads} of 3 next, of an image ${img.width} x ${img.height}');
      return img.toByteData(format: ui.ImageByteFormat.rawRgba);
    }, frame: frame);
    // ignore: avoid_print
    print('STAGE LIGHT: hour ${r.hour.toStringAsFixed(3)}, sun at ${st.light.altitude.toStringAsFixed(1)} degrees, after ${took.inMilliseconds} ms and $drawn shadow passes; '
        'shadow pass ${st.shadowFrameDrawn!.w} x ${st.shadowFrameDrawn!.h} for ${st.shadowFrameDrawn!.towers} towers; '
        'floor ${r.pixels} pixels, ${r.offPlain} off the plain floor, ${r.seen} past the OKLab JND, ${r.tinted} tinted past it, largest deltaEOK ${r.maxDE.toStringAsFixed(4)}; '
        'frame ${frame.width} x ${frame.height} shows ${r.frameShows} of them as drawn, ${r.frameOff} off the plain floor, ${r.frameTinted} tinted past the JND');
    expect(r.hour, greaterThanOrEqualTo(12), reason: 'the day reached noon');
    expect(st.light.altitude, greaterThanOrEqualTo(6), reason: 'in the reference\'s daylight (light(): h >= 6)');
    expect(st.shadowFrameDrawn!.towers, greaterThan(0), reason: 'the chat screen stands boxes on the floor');
    expect(r.offPlain, greaterThan(0), reason: 'the device drew the shadows');
    expect(r.tinted, greaterThan(0), reason: 'the device drew the shadows\' tint');
    expect(r.frameOff, greaterThan(0), reason: 'the device\'s frame shows them');
    expect(r.frameTinted, greaterThan(0), reason: 'the device\'s frame shows the shadows\' tint as drawn');
  }, timeout: const Timeout(Duration(minutes: 3)));
}
