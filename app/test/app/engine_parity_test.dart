// The light and motion against the reference engine: every expected value in
// reference/vectors.json was computed by the reference's own functions
// (docs/design/reference/app-logic.js) on the same scenes, by
// `TZ=UTC node test/app/reference/vectors.js > test/app/reference/vectors.json`.
import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/light.dart';
import 'package:plebian/ui/motion.dart';
import 'package:plebian/ui/shape.dart';
import 'package:plebian/ui/stage.dart';

final v = jsonDecode(File('test/app/reference/vectors.json').readAsStringSync()) as Map<String, dynamic>;

List<double> nums(Object? l) => [for (final x in l! as List) (x as num).toDouble()];

void close(List<double> a, List<double> b, double tol, String why) {
  expect(a.length, b.length, reason: why);
  for (var i = 0; i < a.length; i++) {
    expect(a[i], closeTo(b[i], tol * max(1, b[i].abs())), reason: '$why [$i]');
  }
}

const kinds = {'clear': Kind.clear, 'blue': Kind.blue, 'green': Kind.green, 'yellow': Kind.yellow, 'red': Kind.red, 'orange': Kind.orange};

/// The scene's light: the tuned look at the reference's instant, scroll 0.
final light = Light.at(DateTime.utc(2026, 11, 30, 12), look, const Size(390, 844));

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
