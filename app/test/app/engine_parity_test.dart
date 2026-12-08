// The light and motion against the reference engine: every expected value in
// reference/vectors.json was computed by the reference's own functions
// (docs/design/reference/app-logic.js) on the same scenes, by
// `TZ=UTC node test/app/reference/vectors.js > test/app/reference/vectors.json`.
// The shadow pixels against the artifact's own WebGL: reference/webgl/ holds
// what its canvas drew at one hour in each regime of its light, captured by
// `node test/app/reference/webgl.js <runtime.js>` (its header names the
// browser and the renderer).
import 'dart:convert';
import 'dart:io';
import 'dart:math';
import 'dart:ui' as ui;

import 'package:crypto/crypto.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/light.dart';
import 'package:plebian/ui/motion.dart';
import 'package:plebian/ui/shape.dart';
import 'package:plebian/ui/stage.dart';

import '../support/floor.dart';

final v = jsonDecode(File('test/app/reference/vectors.json').readAsStringSync()) as Map<String, dynamic>;

List<double> nums(Object? l) => [for (final x in l! as List) (x as num).toDouble()];

void close(List<double> a, List<double> b, double tol, String why) {
  expect(a.length, b.length, reason: why);
  for (var i = 0; i < a.length; i++) {
    expect(a[i], closeTo(b[i], tol * max(1, b[i].abs())), reason: '$why [$i]');
  }
}

const kinds = {'clear': Kind.clear, 'blue': Kind.blue, 'green': Kind.green, 'yellow': Kind.yellow, 'red': Kind.red, 'orange': Kind.orange};

/// The scene's light: the tuned look at the reference's instant, scroll 0, the
/// day cycle held at the reference's hour as vectors.js holds it.
final light = Light.at(DateTime.utc(2026, 11, 30, 12), const Look(cycleDay: false), const Size(390, 844));

final webgl = jsonDecode(File('test/app/reference/webgl/webgl.json').readAsStringSync()) as Map<String, dynamic>;

/// An image's RGBA bytes.
Future<List<int>> rgba(WidgetTester t, ui.Image img) async => (await t.runAsync(() => img.toByteData(format: ui.ImageByteFormat.rawRgba)))!.buffer.asUint8List();

/// The scene's boxes: [left, top, width, height], kind, corner radius, angle.
List<({List<double> r, Kind k, double rad, double a})> boxes(String what) => [
      for (final t in (v['scene'] as Map)[what] as List)
        (r: nums(t['r']), k: kinds[t['k']]!, rad: (t['rad'] as num).toDouble(), a: ((t['a'] ?? 0) as num).toDouble()),
    ];

Box4 rect(List<double> r) => [r[0], r[1], r[0] + r[2], r[1] + r[3]];

/// A reference gradient layer as the app's: which walls, which side lit.
(int, bool) wallOf(String dir) => switch (dir) { 'to left' => (0, true), 'to right' => (0, false), 'to top' => (1, true), _ => (1, false) };

void sameLayers(List<Glow> got, List want, String why) {
  final walls = [for (final l in want) if ((l['dir'] as String).startsWith('to ')) l];
  expect(got.length, walls.length, reason: why);
  for (var i = 0; i < got.length; i++) {
    final (ax, near) = wallOf(walls[i]['dir'] as String);
    expect((got[i].ax, got[i].near), (ax, near), reason: '$why layer $i');
    final stops = walls[i]['stops'] as List;
    expect(got[i].stops.length, stops.length, reason: '$why layer $i');
    for (var j = 0; j < stops.length; j++) {
      final (c, at) = got[i].stops[j];
      final w = nums(stops[j]['rgba']);
      expect(at, closeTo((stops[j]['at'] as num).toDouble(), .051), reason: '$why layer $i stop $j at');
      if (w[3] == 0) {
        expect(c.a, 0, reason: '$why layer $i stop $j: no light');
        continue;
      }
      expect((c.r * 255).round(), closeTo(w[0], 1), reason: '$why layer $i stop $j r');
      expect((c.g * 255).round(), closeTo(w[1], 1), reason: '$why layer $i stop $j g');
      expect((c.b * 255).round(), closeTo(w[2], 1), reason: '$why layer $i stop $j b');
      expect(c.a, closeTo(w[3], .003), reason: '$why layer $i stop $j alpha');
    }
  }
}

void main() {
  group('light', () {
    test('the shader is the reference\'s, changed only where Flutter needs it', () {
      // Flutter's runtime effects: a version and its include, an output, the
      // fragment position from FlutterFragCoord (flipped to GL's bottom-up rows,
      // so the per-pixel jitter is the same), float uniforms only, and each
      // tower's absorption padded to a vec4.
      var ref = v['shader'] as String;
      ref = ref
          .replaceFirst('precision highp float;\n', '#version 460 core\n#include <flutter/runtime_effect.glsl>\nprecision highp float;\nout vec4 fragColor;\nvec2 glFrag;\n')
          .replaceFirst('#define N __N__', '#define N $shadowTowers')
          .replaceFirst('uniform int uCount;', 'uniform float uCount;')
          .replaceFirst('uniform vec3 uAl[N];', 'uniform vec4 uAl[N];')
          .replaceAll('uAl[j]*', 'uAl[j].rgb*')
          .replaceAll('al=uAl[i];', 'al=uAl[i].rgb;')
          .replaceAll('-uAl[i]*', '-uAl[i].rgb*')
          .replaceAll('if(j>=uCount)', 'if(float(j)>=uCount)')
          .replaceAll('if(i>=uCount)', 'if(float(i)>=uCount)')
          .replaceFirst(' vec2 P=vec2(gl_FragCoord.x,uRes.y-gl_FragCoord.y)*uPx;', ' glFrag=vec2(FlutterFragCoord().x,uRes.y-FlutterFragCoord().y);\n vec2 P=vec2(glFrag.x,uRes.y-glFrag.y)*uPx;')
          .replaceAll('gl_FragCoord.xy', 'glFrag.xy')
          .replaceFirst('gl_FragColor=', 'fragColor=');
      expect(File('shaders/glass.frag').readAsStringSync().trimRight(), ref.trimRight());
    });

    test('each kind absorbs as the reference tunes it', () {
      for (final MapEntry(:key, :value) in (v['kindAbs'] as Map).entries) {
        close(absorption(kinds[key]!, 76), nums(value), 1e-9, key as String);
      }
    });

    test('the tuned light: the lamp, sun and sky colours, exposure, the ink shift', () {
      final l = v['light'] as Map;
      close([light.sun.$1, light.sun.$2, light.sun.$3], nums(l['S']), 1e-9, 'lamp');
      close(light.sc, nums(l['sc']), 1e-9, 'sun colour');
      close(light.sk, nums(l['sk']), 1e-9, 'sky colour');
      close(light.illum, nums(l['illum']), 1e-9, 'illuminance');
      close(light.kd, nums(l['Kd']), 1e-9, 'direct');
      expect(light.beta, closeTo((l['beta'] as num).toDouble(), 1e-9));
      expect(light.lzc, closeTo((l['Lzc'] as num).toDouble(), 1e-9));
      expect([light.h, light.lamp, light.opq, light.chroma], [l['H'], l['lamp'], l['opq'], l['chroma']]);
    });

    test('the shadow pass gets the towers and the light the reference gives its shader', () {
      final s = v['shadow'] as Map;
      final ts = boxes('towers');
      final f = shadowFrame(light, const Size(390, 844), 0, [
        for (final t in ts)
          (
            x: t.r[0] + t.r[2] / 2,
            y: t.r[1] + t.r[3] / 2,
            hw: t.r[2] / 2,
            hh: t.r[3] / 2,
            a: t.a,
            req: CushionGeometry.of(Size(t.r[2], t.r[3]), t.rad).req,
            kind: t.k,
          ),
      ]);
      final u = f.uniforms;
      expect(f.towers, s['count']);
      expect(u[2], s['px']);
      // The reference's canvas starts above the screen; both are put on the screen.
      final ctop = (s['ctop'] as num).toDouble();
      final c = nums(s['C']), q = nums(s['Q']), al = nums(s['AL']);
      for (var i = 0; i < f.towers; i++) {
        close([u[4 + 4 * i], u[4 + 4 * i + 1] + f.top, u[6 + 4 * i], u[7 + 4 * i]], [c[4 * i], c[4 * i + 1] + ctop, c[4 * i + 2], c[4 * i + 3]], 1e-6, 'tower $i');
        close(u.sublist(100 + 4 * i, 103 + 4 * i), q.sublist(4 * i, 4 * i + 3), 1e-4, 'tower $i turn and corner');
        close(u.sublist(196 + 4 * i, 199 + 4 * i), al.sublist(3 * i, 3 * i + 3), 1e-6, 'tower $i absorption');
      }
      final tail = u.sublist(292);
      expect(tail[0], s['H']);
      close([tail[1], tail[2] + f.top, tail[3]], [nums(s['sun'])[0], nums(s['sun'])[1] + ctop, nums(s['sun'])[2]], 1e-6, 'lamp');
      close(tail.sublist(4, 7), nums(s['sunCol']), 1e-6, 'sun colour');
      close(tail.sublist(7, 10), nums(s['skyCol']), 1e-6, 'sky colour');
      close(tail.sublist(10, 13), nums(s['ior']), 1e-6, 'refraction');
      close(tail.sublist(13), [s['blue'], s['lamp'], s['opq'], s['chroma']].map((x) => (x as num).toDouble()).toList(), 1e-6, 'ink shift, lamp, opacity, colour');
    });

    test('the WebGL capture holds one hour in each regime of the reference\'s light(): 0, 5.25, 5.5, 6 and 12', () {
      expect([for (final s in webgl['shots'] as List) (s as Map)['hour']], [0, 5.25, 5.5, 6, 12]);
    });

    test('the WebGL capture is of the reference as it stands', () {
      final page = sha256.convert(File('../docs/design/reference/App.dc.html').readAsBytesSync());
      expect(webgl['page'], 'docs/design/reference/App.dc.html sha256 $page', reason: 'a changed reference is captured again (test/app/reference/webgl.js)');
    });

    for (final shot in (webgl['shots'] as List).cast<Map<String, dynamic>>()) {
      final hour = (shot['hour'] as num).toDouble();
      testWidgets('the shadow pass draws the artifact\'s WebGL pixels at $hour h, ${shot['regime']}', (t) async {
        await t.runAsync(() => Stage.load());
        expect(Stage.program, isNotNull, reason: 'the shader loads');
        final u = {for (final MapEntry(:key, :value) in (shot['uniforms'] as Map).entries) key as String: nums(value)};
        final l = Light.at(DateTime.utc(2026, 11, 30, 12), Look(cycleDay: false, hour: hour), const Size(390, 844));
        expect('(h ${l.altitude.toStringAsFixed(1)})', isIn(shot['regime'] as String), reason: 'the sun stands where the capture says, in its regime');
        // The artifact's canvas starts M px above the scrolled page, on its
        // pixel grid (sizeGL: M = 210 for a 390 x 844 screen; draw(): ctop);
        // the app's at the screen's top, on the same grid. The app's pass is
        // drawn on the artifact's canvas: its towers where the artifact put
        // them, its lamp the canvas's offset lower, over the canvas's height.
        final px = u['uPx']!.single, ctop = (shot['ctop'] as num).toDouble(), scroll = (shot['scroll'] as num).toDouble();
        expect(ctop, px * ((scroll - 210) / px).floor(), reason: 'the canvas stands where draw() puts it');
        final m = scroll - ctop, n = u['uCount']!.single.toInt();
        final c = u['uC']!, q = u['uQ']!, al = u['uAl']!;
        final f0 = shadowFrame(l, Size(390, 2.0 * u['uRes']![1]), 0, [
          for (var i = 0; i < n; i++)
            (
              x: c[4 * i],
              y: c[4 * i + 1],
              hw: c[4 * i + 2],
              hh: c[4 * i + 3],
              a: atan2(q[4 * i + 1], q[4 * i]),
              req: q[4 * i + 2],
              kind: Kind.values.firstWhere((k) => List.generate(3, (j) => (absorption(k, l.h)[j] - al[3 * i + j]).abs() < 1e-9).every((x) => x), orElse: () => fail('tower $i: no kind absorbs ${al.sublist(3 * i, 3 * i + 3)}')),
            ),
        ]);
        final sunY = 4 + 3 * 4 * shadowTowers + 2;
        final f = (top: f0.top, w: f0.w, h: f0.h, towers: f0.towers, uniforms: [...f0.uniforms]..[sunY] += m);
        expect([f.w, f.h, f.towers], [shot['w'], shot['h'], n]);
        final pad = [for (var i = 0; i < shadowTowers; i++) ...[...al.sublist(3 * i, 3 * i + 3), 0.0]];
        close(f.uniforms, [...u['uRes']!, ...u['uPx']!, n.toDouble(), ...c, ...q, ...pad, ...u['uH']!, ...u['uSun']!, ...u['uSunCol']!, ...u['uSkyCol']!, ...u['uIOR']!, ...u['uBlue']!, ...u['uLamp']!, ...u['uOpq']!, ...u['uChroma']!], 1e-6, 'uniforms at $hour h');

        final want = await t.runAsync(() async {
          final frame = await (await ui.instantiateImageCodec(File('test/app/reference/webgl/${shot['file']}').readAsBytesSync())).getNextFrame();
          return frame.image;
        });
        final w = await rgba(t, want!), got = await rgba(t, drawShadows(Stage.program!, f));
        final plain = await rgba(t, drawShadows(Stage.program!, (top: f.top, w: f.w, h: f.h, towers: 0, uniforms: [...f.uniforms]..[3] = 0)));
        // Both sides compute the same floats and round each to 8 bits: they
        // may differ by one step (floor.dart, lsb), by no more.
        var worst = 0, off = 0, seen = 0, tinted = 0;
        final shades = <int>{};
        for (var p = 0; p < f.w * f.h; p++) {
          final i = 4 * p;
          worst = max(worst, [0, 1, 2].map((k) => (got[i + k] - w[i + k]).abs()).reduce(max));
          shades.add(w[i] << 16 | w[i + 1] << 8 | w[i + 2]);
          if ([0, 1, 2].any((k) => (w[i + k] - plain[i + k]).abs() > lsb)) off++;
          if (deltaEOK(w.sublist(i, i + 3), plain.sublist(i, i + 3)) >= jnd) seen++;
          if (deltaTint(w.sublist(i, i + 3), plain.sublist(i, i + 3)) >= jnd) tinted++;
        }
        // ignore: avoid_print
        print('webgl $hour h: worst channel step $worst; artifact pixels off the plain floor $off, at or past the OKLab JND $seen, tinted past it $tinted, of ${f.w * f.h}');
        expect(shades.length, greaterThan(1), reason: 'the capture holds a picture');
        expect(worst, lessThanOrEqualTo(lsb), reason: 'every pixel within one 8-bit step of the artifact\'s WebGL');
        if (hour == 12) expect(tinted, greaterThan(0), reason: 'in daylight the artifact\'s floor shows its shadows\' tint');
      }, timeout: const Timeout(Duration(minutes: 5)));
    }

    test('face light: towers, the float and a nested box, through their walls', () {
      final ts = boxes('towers');
      final els = [for (final t in ts) (r: rect(t.r), a: absorption(t.k, 76))];
      final g = v['glow'] as Map;
      for (final (i, t) in ts.indexed) {
        sameLayers(glow(light, rect(t.r), enc01(t.k.color), absorption(t.k, 76), i, els), g['towers'][i] as List, 'tower $i');
      }
      final lit = boxes('lit').first;
      sameLayers(glow(light, rect(lit.r), enc01(K.vivid), absorption(Kind.vivid, 76), -1, els), g['lit'][0] as List, 'float');
      final n = boxes('nested').first;
      sameLayers(glow(light, rect(n.r), enc01(n.k.color), absorption(n.k, 76), 3, els), g['nested'][0] as List, 'nested');
    });

    test('slab light: the walls over the lit 125° base', () {
      final els = [for (final t in boxes('towers')) (r: rect(t.r), a: absorption(t.k, 76))];
      final g = v['glow'] as Map;
      for (final (i, s) in ((v['scene'] as Map)['slabs'] as List).indexed) {
        final r = nums(s);
        final want = g['slabs'][i] as List;
        sameLayers(slabGlow(light, rect(r), els), want, 'slab $i');
        final base = want.firstWhere((l) => l['dir'] == '125deg')['stops'] as List;
        for (final (j, c) in K.slabStops.indexed) {
          final w = nums(base[j]['rgba']), got = light.slabStop(c);
          expect([(got.r * 255).round(), (got.g * 255).round(), (got.b * 255).round()], [w[0], w[1], w[2]], reason: 'slab base stop $j');
        }
      }
    });
  });

  group('motion', () {
    final p = Phys(look);
    World world() => World(p);
    Mass mass(double hw, double hh, {double x = 0, double y = 0, double a = 0, double? hx0, double? hy0, int mode = 0, double vx = 0, double vy = 0, double va = 0}) => Mass()
      ..alive = true
      ..glass = Kind.clear
      ..layer = 'chat'
      ..measure((hx0 ?? x) - hw, (hy0 ?? y) - hh, 2 * hw, 2 * hh)
      ..hx0 = hx0 ?? x
      ..hy0 = hy0 ?? y
      ..x = x
      ..y = y
      ..a = a
      ..mode = mode
      ..vx = vx
      ..vy = vy
      ..va = va;

    test('the physics the Look sets', () {
      final ph = v['phys'] as Map;
      expect([p.h, p.t, p.curl], [ph['H'], ph['T'], ph['curl']]);
      expect(p.g, closeTo((ph['g'] as num).toDouble(), 1e-6));
    });

    test('travel takes T × √(distance / viewport width)', () {
      final w = world();
      close([for (final d in const [0.0, 10.0, 97.5, 390.0, 800.0]) w.iceT(d)], nums(v['iceT']), 1e-6, 'travel');
      expect(w.iceT(5, Mass()..a = .4..hw = 100..hh = 30), closeTo((v['iceTTurned'] as num).toDouble(), 1e-6), reason: 'a turned box counts its sweep');
    });

    test('a curl home: eased along the way, the sideways part and the spin', () {
      final c = v['curl'] as Map;
      final w = world(), b = mass(120, 24, hx0: 195, hy0: 300);
      w.curlFrom(b, [600, 360, .3], null, w.iceT(405));
      expect(b.cT, closeTo((c['T'] as num).toDouble(), 1e-9));
      for (final (i, f) in [0.0, .25, .5, .75, 1].indexed) {
        b
          ..ct = f * b.cT
          ..mode = 2;
        w.curlPose(b);
        close([b.x, b.y, b.a, b.vx, b.vy, b.va], nums((c['poses'] as List)[i]), 1e-6, 'pose at $f');
      }
      expect(b.mode, 0, reason: 'at rest, exactly home');
    });

    for (final (name, ice) in [('stones', false), ('lane', true)]) {
      test('$name come in from the far side around what stands on the page', () {
        final w = world();
        final g = [mass(181, 24, hx0: 195, hy0: 92), mass(142, 23, hx0: 234, hy0: 145), mass(155, 60, hx0: 169, hy0: 234)];
        final stay = mass(181, 70, x: 195, y: 400);
        w.startStones(g, -1, ice: ice, all: [...g, stay]);
        for (final (i, b) in g.indexed) {
          final want = (v[name] as List)[i] as Map;
          close([b.x, b.y, b.a, b.cA, b.cB, b.cax, b.cay, b.ca0, b.cT], [for (final k in ['x', 'y', 'a', 'cA', 'cB', 'cax', 'cay', 'ca0', 'cT']) (want[k] as num).toDouble()], 1e-6, '$name $i');
        }
      });
    }

    test('the wind blows a page off: its force, then twelve frames of gusts, friction and contact', () {
      final w = world();
      final g = [mass(181, 24, x: 195, y: 92), mass(120, 40, x: 250, y: 200)];
      w.startWind(g, -1);
      expect(g[0].wA, closeTo((v['windA'] as num).toDouble(), 1e-6 * (v['windA'] as num)));
      for (var i = 0; i < 12; i++) {
        w.step(1 / 60, g);
        for (final (j, b) in g.indexed) {
          close([b.x, b.y, b.a, b.vx, b.vy, b.va, b.alive ? 1 : 0], nums(((v['wind'] as List)[i] as List)[j]), 1e-5, 'frame $i box $j');
        }
      }
    });

    test('nothing passes through anything: a box thrown at one standing bounces off it', () {
      final w = world();
      final pb = mass(60, 20, x: 160, y: 110, mode: 1, vx: -600, va: .2)
        ..wA = 0
        ..ws = -1
        ..wseed = 1;
      final qb = mass(80, 25, x: 20, y: 120);
      for (var i = 0; i < 12; i++) {
        w.step(1 / 60, [pb, qb]);
        close([pb.x, pb.y, pb.a, pb.vx, pb.vy, pb.va, qb.x, qb.y], nums((v['collide'] as List)[i]), 1e-5, 'frame $i');
      }
    });

    test('a box in the wind meets one standing: contact, push and impulse with friction', () {
      final pb = mass(60, 20, x: 100, y: 100, a: .2, mode: 1, vx: -300, vy: 10, va: .5);
      final qb = mass(80, 25, x: 20, y: 120);
      final c = World.obb(pb, qb)!;
      final o = v['obb'] as Map;
      close([c.nx, c.ny, c.d, c.x, c.y], [for (final k in ['nx', 'ny', 'd', 'x', 'y']) (o[k] as num).toDouble()], 1e-9, 'contact');
      World.resolve(pb, qb, c);
      close([pb.x, pb.y, pb.vx, pb.vy, pb.va, qb.x, qb.y, qb.vx, qb.vy, qb.va], nums(v['resolve']), 1e-6, 'after');
    });
  });
}
