// What the stage's floor shows: the shadow pass it drew, against the same pass
// drawn with no towers (the plain lit floor, pixel for pixel, its dither the
// same), read where no box covers the floor. Shared by the widget test on the
// host and the integration test on a device.
import 'dart:math';
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:plebian/ui/stage.dart';

/// The day the floor is read on: the WebGL capture's (app/reference/webgl/
/// webgl.json's instant), where the shadow pass is the artifact's to one 8-bit
/// step (engine_parity_test). The sun's path moves with the date, and what
/// the floor shows at noon with it.
final captureDay = DateTime(2026, 11, 30, 12);

/// One step of 8-bit sRGB: two renders of the same value can differ by it
/// once each is rounded to 8 bits.
const lsb = 1;

/// OKLab's just noticeable difference, the JND the CSS Color Module Level 4
/// gamut mapping takes in deltaEOK (§13.2, "JND = 0.02").
const jnd = 0.02;

/// Floor pixels read; those off the plain floor by more than [lsb]; those a
/// [jnd] or more from it (deltaEOK); those whose colour, not only lightness,
/// moved a [jnd] or more (OKLab a, b: the shadow's tint); the largest
/// deltaEOK; the hour lit. With a frame: the floor pixels the frame shows as
/// the shadow pass drew them (to [lsb]), and of those, the ones off the plain
/// floor and the ones tinted a [jnd] or more (-1 without a frame).
typedef FloorReading = ({int pixels, int offPlain, int seen, int tinted, double maxDE, double hour, int frameShows, int frameOff, int frameTinted});

/// OKLab of an 8-bit sRGB colour (Ottosson's matrices; the sRGB transfer of
/// IEC 61966-2-1, as the display reads the bytes).
List<double> oklab(int r, int g, int b) {
  double lin(int v) {
    final c = v / 255;
    return c <= 0.04045 ? c / 12.92 : pow((c + 0.055) / 1.055, 2.4).toDouble();
  }

  final l = [lin(r), lin(g), lin(b)];
  final m = [
    0.4122214708 * l[0] + 0.5363325363 * l[1] + 0.0514459929 * l[2],
    0.2119034982 * l[0] + 0.6806995451 * l[1] + 0.1073969566 * l[2],
    0.0883024619 * l[0] + 0.2817188376 * l[1] + 0.6299787005 * l[2],
  ].map((v) => pow(v, 1 / 3).toDouble()).toList();
  return [
    0.2104542553 * m[0] + 0.7936177850 * m[1] - 0.0040720468 * m[2],
    1.9779984951 * m[0] - 2.4285922050 * m[1] + 0.4505937099 * m[2],
    0.0259040371 * m[0] + 0.7827717662 * m[1] - 0.8086757660 * m[2],
  ];
}

double deltaEOK(List<int> p, List<int> q) {
  final a = oklab(p[0], p[1], p[2]), b = oklab(q[0], q[1], q[2]);
  return sqrt(pow(a[0] - b[0], 2) + pow(a[1] - b[1], 2) + pow(a[2] - b[2], 2));
}

/// The colour part of [deltaEOK]: the distance in OKLab's a, b alone.
double deltaTint(List<int> p, List<int> q) {
  final a = oklab(p[0], p[1], p[2]), b = oklab(q[0], q[1], q[2]);
  return sqrt(pow(a[1] - b[1], 2) + pow(a[2] - b[2], 2));
}

/// Reads the floor the stage [st] last drew; [bytes] reads an image's RGBA
/// (in a widget test through runAsync). [frame], when given, is the screen
/// as rasterised, one pixel a logical pixel, its origin the stage's.
Future<FloorReading> readFloor(StageState st, Future<ByteData?> Function(ui.Image) bytes, {ui.Image? frame}) async {
  final f = st.shadowFrameDrawn!, img = st.shadowImage!;
  final plainFrame = (top: f.top, w: f.w, h: f.h, towers: 0, uniforms: [...f.uniforms]..[3] = 0);
  final plain = drawShadows(Stage.program!, plainFrame);
  final got = (await bytes(img))!.buffer.asUint8List(), bare = (await bytes(plain))!.buffer.asUint8List();
  plain.dispose();
  final shown = frame == null ? null : (await bytes(frame))!.buffer.asUint8List();
  final px = f.uniforms[2];
  final boxes = [
    for (final g in st.scene.glass) if (g.mounted && g.rect != null) g.rect!,
    for (final s in st.scene.slabs) if (s.rect != null) s.rect!,
  ];
  var pixels = 0, off = 0, seen = 0, tinted = 0, frameShows = shown == null ? -1 : 0, frameOff = frameShows, frameTinted = frameShows;
  var maxDE = 0.0;
  for (var y = 0; y < f.h; y++) {
    for (var x = 0; x < f.w; x++) {
      final c = ui.Offset((x + .5) * px, f.top + (y + .5) * px);
      if (boxes.any((r) => r.contains(c))) continue;
      final i = 4 * (y * f.w + x);
      final p = [got[i], got[i + 1], got[i + 2]], q = [bare[i], bare[i + 1], bare[i + 2]];
      pixels++;
      if ([0, 1, 2].any((k) => (p[k] - q[k]).abs() > lsb)) off++;
      final d = deltaEOK(p, q);
      if (d >= jnd) seen++;
      final tint = deltaTint(p, q) >= jnd;
      if (tint) tinted++;
      maxDE = max(maxDE, d);
      final fx = c.dx.floor(), fy = c.dy.floor();
      if (shown == null || fx >= frame!.width || fy < 0 || fy >= frame.height) continue;
      final j = 4 * (fy * frame.width + fx);
      final s = [shown[j], shown[j + 1], shown[j + 2]];
      if ([0, 1, 2].any((k) => (s[k] - p[k]).abs() > lsb)) continue;
      frameShows++;
      if ([0, 1, 2].any((k) => (s[k] - q[k]).abs() > lsb)) frameOff++;
      if (tint) frameTinted++;
    }
  }
  return (pixels: pixels, offPlain: off, seen: seen, tinted: tinted, maxDE: maxDE, hour: st.light.hour, frameShows: frameShows, frameOff: frameOff, frameTinted: frameTinted);
}
