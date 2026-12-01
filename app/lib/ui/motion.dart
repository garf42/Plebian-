// Boxes as physical bodies (conventions: Motion): mass from area, friction on
// the ground, collisions as rotated boxes; a page left is blown off by a
// gusting wind in the direction of travel, a page arrived at slides in like
// curling stones and settles exactly in place, and anything that moves in
// place curls home over T × √(distance / viewport width). Port of
// docs/design/reference/app-logic.js phys, rest, iceT, curlFrom, curlPose,
// startStones, startWind, windStep, obb, resolve, segHits, offstage, release,
// clearOf and step; the physical constants are the reference's, uncited there
// too (build/gaps.md G051).
import 'dart:math';

import 'kit.dart';

/// The physics the Look sets: tower height, the motion unit, the curl, and
/// the reference's ground: gravity scaled to the tower (76 px stands for
/// 0.12 m), friction, restitution and the wind's gusts.
class Phys {
  Phys(Look look)
      : h = look.towerHeight,
        t = max(0.2, look.transition),
        curl = look.curl,
        g = 9.81 * look.towerHeight / 0.12;
  final double h, t, curl, g;
  static const mu = 0.0168, e = 0.55, mub = 0.45, sig = 0.3, psi = 0.3;
}

/// One body: where it is laid out, where it is drawn, and how it moves.
/// Positions are in its space (a page's scrolling content, or the viewport for
/// a float); [ox], [oy] place that space on the viewport.
class Mass {
  Mass([this.key]);
  String? key;

  /// 0 at rest, 1 in the wind, 2 curling home, 3 waiting for its way to clear.
  int mode = 0;
  bool alive = false;

  /// Drawn pose: centre and angle, and their velocities.
  double x = 0, y = 0, a = 0, vx = 0, vy = 0, va = 0;

  /// Laid out: centre and half sizes; drawn half sizes; home.
  double lx = 0, ly = 0, lhw = 1, lhh = 1, hw = 1, hh = 1, hx0 = 0, hy0 = 0;
  double? phx, phy;
  double m = 4, inertia = 1, rad = 0;

  /// Space origin on the viewport.
  double ox = 0, oy = 0;

  /// A tower of this kind, in a page's content (floats and nested boxes are lit, not towers).
  Kind? glass;
  bool content = true;
  bool grow = false, sz = false, vt = false, ghost = false, keep = false;
  double sh0 = 0, shf = 0;
  double cA = 0, cB = 0, cax = 1, cay = 0, cbx = 0, cby = 1, ca0 = 0, cT = 1e-3, ct = 0;
  double wA = 0, ws = -1, wt = 0;
  int wseed = 0;
  List<Mass>? wait, wgrp;
  void Function()? onRest;
  void Function(double)? onP;

  /// Which page it is on.
  Object? layer;

  // Placement while stones are lined up.
  double xs = 0, ex = 0;

  /// Lays the body out at [l] (left, top, width, height in its space).
  void measure(double left, double top, double w, double h) {
    lx = left + w / 2;
    ly = top + h / 2;
    lhw = max(1, w / 2);
    lhh = max(1, h / 2);
    if (!sz) {
      hw = lhw;
      hh = lhh;
    }
    m = 4 * hw * hh;
    inertia = m * (hw * hw + hh * hh) / 3;
  }
}

/// The world the bodies move in.
class World {
  World(this.p, {this.vw = 390, this.vh = 844});
  Phys p;
  double vw, vh;

  /// Simulated time, for the gusts.
  double clock = 0;
  int gust = 0;

  /// The lamp and the tower height, for whether a tower's shadow is still on view.
  ({double x, double y, double z, double lamp, double rh})? lamp;

  void rest(Mass b) {
    b
      ..mode = 0
      ..x = b.hx0
      ..y = b.hy0
      ..a = 0
      ..vx = 0
      ..vy = 0
      ..va = 0;
    if (b.sz) {
      b
        ..hh = b.shf
        ..sz = false;
    }
    final f = b.onRest;
    if (f != null) {
      b.onRest = null;
      f();
    }
  }

  /// The time to travel [d]: T × √(d / vw), counting a turned body's sweep.
  double iceT(double d, [Mass? b]) {
    final s = max(d, b == null ? 0.0 : b.a.abs() * sqrt(b.hw * b.hw + b.hh * b.hh));
    return p.t * sqrt(min(1, s / vw));
  }

  /// Curls [b] home from [start] (x, y, angle; its pose when null) over [t],
  /// along [along] (the line home when null).
  void curlFrom(Mass b, List<double>? start, List<double>? along, double t) {
    final x = start != null ? start[0] : b.x, y = start != null ? start[1] : b.y, a = start != null ? start[2] : b.a;
    final dx = x - b.hx0, dy = y - b.hy0;
    var ax = 1.0, ay = 0.0;
    if (along != null) {
      ax = along[0];
      ay = along[1];
    } else {
      final d = sqrt(dx * dx + dy * dy);
      if (d > 1e-6) {
        ax = dx / d;
        ay = dy / d;
      }
    }
    final bx = -ay, by = ax;
    var a0 = a % (2 * pi);
    if (a0 > pi) a0 -= 2 * pi;
    if (a0 < -pi) a0 += 2 * pi;
    b
      ..cA = dx * ax + dy * ay
      ..cB = dx * bx + dy * by
      ..cax = ax
      ..cay = ay
      ..cbx = bx
      ..cby = by
      ..ca0 = a0
      ..cT = max(t, 1e-3)
      ..ct = 0
      ..mode = 2;
    curlPose(b);
  }

  /// The curl at its time: the offset along the way eases out as (1 − u)²,
  /// the sideways part as 1 − u³(4 − 3u), the spin with the first.
  void curlPose(Mass b) {
    final u = min(1.0, b.ct / b.cT), r = 1 - u, q = r * r, h = 1 - u * u * u * (4 - 3 * u);
    final dq = -2 * r / b.cT, dh = -12 * u * u * r / b.cT;
    b
      ..x = b.hx0 + b.cax * b.cA * q + b.cbx * b.cB * h
      ..y = b.hy0 + b.cay * b.cA * q + b.cby * b.cB * h
      ..a = b.ca0 * q;
    if (b.sz) b.hh = b.shf + (b.sh0 - b.shf) * q;
    b
      ..vx = b.cax * b.cA * dq + b.cbx * b.cB * dh
      ..vy = b.cay * b.cA * dq + b.cby * b.cB * dh
      ..va = b.ca0 * dq;
    if (u >= 1) rest(b);
  }

  /// Lines [list] up past the edge they come in from ([s] −1: from the right)
  /// and sends them home on curling paths; [ice] times them by distance (new
  /// items) rather than T (a page arriving). [all] is every body, for the
  /// boxes already standing on the page.
  void startStones(List<Mass> list, double s, {bool ice = false, required Iterable<Mass> all}) {
    final bCurl = p.curl;
    for (final space in [true, false]) {
      final g = list.where((b) => b.content == space).toList();
      if (g.isEmpty) continue;
      void place(double th) {
        final c = cos(th).abs(), sn = sin(th).abs();
        final ord = [...g]..sort((p, q) => s < 0 ? p.hx0.compareTo(q.hx0) : q.hx0.compareTo(p.hx0));
        final done = <Mass>[];
        for (final b in ord) {
          final ex = b.hw * c + b.hh * sn;
          var xs = s < 0 ? vw + ex : -ex;
          for (final p in done) {
            if (b.hy0 - b.hh < p.hy0 + p.hh && b.hy0 + b.hh > p.hy0 - p.hh) xs = s < 0 ? max(xs, p.xs + p.ex + ex) : min(xs, p.xs - p.ex - ex);
          }
          b
            ..xs = xs
            ..ex = ex;
          done.add(b);
        }
      }

      double clear(double cap) {
        var th = cap;
        for (var i = 0; i < g.length; i++) {
          for (var j = i + 1; j < g.length; j++) {
            final p = g[i], q = g[j], sum = p.hh + q.hh, gap = (q.hy0 - p.hy0).abs() - sum;
            if (gap < 0) continue;
            for (var k = 1; k <= 10; k++) {
              final f = k / 10, dx = (q.hx0 - p.hx0) + ((q.xs - q.hx0) - (p.xs - p.hx0)) * f;
              final r = sqrt((sum + gap) * (sum + gap) + dx * dx), tm = acos(min(1, sum / r)) - atan2(dx.abs(), sum + gap);
              th = min(th, max(0, tm) / f);
            }
          }
        }
        return th;
      }

      place(0);
      final am = g.map((b) => (b.xs - b.hx0).abs()).reduce(max);
      final t = ice ? p.t * sqrt(min(1, am / vw)) : p.t;
      var bl = ice ? bCurl * min(1, am / vw) : bCurl;
      var gb = double.infinity, ga = double.infinity, hwm = 1.0;
      final obst = [for (final o in all) if (o.alive && o.content == space && o.mode != 1 && o.layer == g[0].layer && !g.contains(o)) o];
      for (final b in g) {
        hwm = max(hwm, b.hw);
        for (final o in obst) {
          if (s < 0 ? o.hx0 + o.hw <= b.hx0 - b.hw : o.hx0 - o.hw >= b.hx0 + b.hw) continue;
          final below = (o.hy0 - o.hh) - (b.hy0 + b.hh), above = (b.hy0 - b.hh) - (o.hy0 + o.hh);
          if (below >= 0) {
            gb = min(gb, below);
          } else if (above >= 0) {
            ga = min(ga, above);
          }
        }
      }
      if (gb < double.infinity) bl = min(bl, gb / 2);
      var th = clear(atan2(6 * bl, max(am, 1)));
      if (gb < double.infinity) th = min(th, max(0, gb - bl) / hwm);
      if (ga < double.infinity) th = min(th, ga / hwm);
      place(th);
      th = clear(th);
      for (final b in g) {
        curlFrom(b, [b.xs, b.hy0 + bl, s * th], [-s, 0], t);
      }
    }
  }

  /// Sets the wind on [list], blowing toward [s] (−1: left): one force for
  /// all, strong enough to clear the farthest box off the screen within T
  /// against friction.
  void startWind(List<Mass> list, double s) {
    final t = p.t, tau = t / 6, seed = ++gust;
    var aMax = 0.0;
    for (final b in list) {
      final c = cos(b.a).abs(), sn = sin(b.a).abs();
      final ex = b.hw * c + b.hh * sn, ey = b.hw * sn + b.hh * c;
      final d = max(0.0, s < 0 ? b.x + b.ox + ex : vw - (b.x + b.ox - ex));
      final k = 2 * ey / b.m;
      final need = 2 * (d - b.vx * s * t + 0.5 * Phys.mu * p.g * t * t) / ((t - tau) * (t - tau) * k);
      aMax = max(aMax, need);
    }
    for (final b in list) {
      b
        ..mode = 1
        ..wA = aMax
        ..ws = s
        ..wt = 0
        ..wseed = seed
        ..alive = true
        ..ghost = false
        ..vt = false
        ..onRest = null;
      if (b.sz) {
        b
          ..hh = b.shf
          ..sz = false;
      }
    }
  }

  /// One step of the wind on [b]: pressure on each face it turns to the
  /// wind, with gusts drifting at the wind's speed; ground friction at four
  /// Gauss points.
  void windStep(Mass b, double h) {
    final tau = p.t / 6, ramp = 1 - exp(-b.wt / tau), u = vw / p.t, tt = clock;
    final c = cos(b.a), sn = sin(b.a), ph = b.wseed * 1.7;
    final k1 = 2 * pi / (0.8 * vw), k2 = 2 * pi / (0.37 * vw);
    final faces = [
      [c, sn, b.hh, b.hw],
      [-c, -sn, b.hh, b.hw],
      [-sn, c, b.hw, b.hh],
      [sn, -c, b.hw, b.hh],
    ];
    var fx = 0.0, fy = 0.0, tq = 0.0;
    for (var i = 0; i < 4; i++) {
      final nx = faces[i][0], ny = faces[i][1], hl = faces[i][2], hd = faces[i][3];
      final fx0 = b.x + nx * hd, fy0 = b.y + ny * hd, tx = -ny, ty = nx;
      for (var j = -1; j <= 1; j += 2) {
        final px = fx0 + tx * hl * 0.5 * j, py = fy0 + ty * hl * 0.5 * j;
        final n1 = sin(px * k1 - b.ws * u * k1 * tt + ph) * cos(py * k1 * 0.7 + tt * 1.3 + ph * 0.5);
        final n2 = sin(py * k2 + tt * 2.1 + ph * 1.3) * cos(px * k2 - b.ws * u * k2 * tt);
        final turb = max(0.0, 1 + Phys.sig * (0.65 * n1 + 0.35 * n2));
        final psi = Phys.psi * (0.6 * n2 - 0.4 * n1);
        final wx = b.ws * cos(psi), wy = b.ws * sin(psi);
        final e = -(nx * wx + ny * wy);
        if (e <= 0) continue;
        final f = b.wA * ramp * turb * e * e * hl;
        fx -= nx * f;
        fy -= ny * f;
        tq += (px - b.x) * (-ny * f) - (py - b.y) * (-nx * f);
      }
    }
    final gq = 1 / sqrt(3), mg = Phys.mu * p.g, reg = mg * h;
    for (var i = 0; i < 4; i++) {
      final lx = (i & 1 != 0 ? 1 : -1) * b.hw * gq, ly = (i & 2 != 0 ? 1 : -1) * b.hh * gq;
      final rx = c * lx - sn * ly, ry = sn * lx + c * ly;
      final vix = b.vx - b.va * ry, viy = b.vy + b.va * rx;
      final f = mg * (b.m / 4) / max(sqrt(vix * vix + viy * viy), reg);
      fx -= f * vix;
      fy -= f * viy;
      tq += rx * (-f * viy) - ry * (-f * vix);
    }
    b
      ..vx += fx / b.m * h
      ..vy += fy / b.m * h
      ..va += tq / b.inertia * h;
  }

  /// Contact between two rotated boxes (separating axes), or null: normal,
  /// depth and the contact point.
  static ({double nx, double ny, double d, double x, double y})? obb(Mass p, Mass q) {
    final pc = cos(p.a), ps = sin(p.a), qc = cos(q.a), qs = sin(q.a);
    final ax = [
      [pc, ps],
      [-ps, pc],
      [qc, qs],
      [-qs, qc],
    ];
    final dx = q.x - p.x, dy = q.y - p.y;
    var best = 1e9, nx = 0.0, ny = 0.0, bi = 0;
    for (var i = 0; i < 4; i++) {
      final ux = ax[i][0], uy = ax[i][1];
      final rp = p.hw * (pc * ux + ps * uy).abs() + p.hh * (-ps * ux + pc * uy).abs();
      final rq = q.hw * (qc * ux + qs * uy).abs() + q.hh * (-qs * ux + qc * uy).abs();
      final d = dx * ux + dy * uy, o = rp + rq - d.abs();
      if (o <= 0) return null;
      if (o < best) {
        best = o;
        nx = d < 0 ? -ux : ux;
        ny = d < 0 ? -uy : uy;
        bi = i;
      }
    }
    List<List<double>> verts(Mass b, double c, double s) => [
          for (final v in const [
            [1, 1],
            [1, -1],
            [-1, 1],
            [-1, -1],
          ])
            [b.x + c * b.hw * v[0] - s * b.hh * v[1], b.y + s * b.hw * v[0] + c * b.hh * v[1]],
        ];
    final vs = bi < 2
        ? [for (final v in verts(q, qc, qs)) (v, v[0] * nx + v[1] * ny)]
        : [for (final v in verts(p, pc, ps)) (v, -(v[0] * nx + v[1] * ny))];
    vs.sort((m, n) => m.$2.compareTo(n.$2));
    var cx = vs[0].$1[0], cy = vs[0].$1[1];
    if (vs[1].$2 - vs[0].$2 < best) {
      cx = (cx + vs[1].$1[0]) / 2;
      cy = (cy + vs[1].$1[1]) / 2;
    }
    return (nx: nx, ny: ny, d: best, x: cx, y: cy);
  }

  /// Pushes [p] and [q] apart and exchanges an impulse with friction; only
  /// bodies in the wind are free, the rest stand like walls.
  static void resolve(Mass p, Mass q, ({double nx, double ny, double d, double x, double y}) c) {
    final ip = p.mode == 1 ? 1 / p.m : 0.0, iq = q.mode == 1 ? 1 / q.m : 0.0;
    final iIp = p.mode == 1 ? 1 / p.inertia : 0.0, iIq = q.mode == 1 ? 1 / q.inertia : 0.0;
    if (ip + iq == 0) return;
    final corr = 0.8 * c.d / (ip + iq);
    p
      ..x -= c.nx * corr * ip
      ..y -= c.ny * corr * ip;
    q
      ..x += c.nx * corr * iq
      ..y += c.ny * corr * iq;
    final rpx = c.x - p.x, rpy = c.y - p.y, rqx = c.x - q.x, rqy = c.y - q.y;
    final rvx = (q.vx - q.va * rqy) - (p.vx - p.va * rpy), rvy = (q.vy + q.va * rqx) - (p.vy + p.va * rpx);
    final vn = rvx * c.nx + rvy * c.ny;
    if (vn >= 0) return;
    void app(double jx, double jy) {
      p
        ..vx -= jx * ip
        ..vy -= jy * ip
        ..va -= (rpx * jy - rpy * jx) * iIp;
      q
        ..vx += jx * iq
        ..vy += jy * iq
        ..va += (rqx * jy - rqy * jx) * iIq;
    }

    final rpn = rpx * c.ny - rpy * c.nx, rqn = rqx * c.ny - rqy * c.nx;
    final j = -(1 + Phys.e) * vn / (ip + iq + rpn * rpn * iIp + rqn * rqn * iIq);
    app(j * c.nx, j * c.ny);
    final tx = -c.ny, ty = c.nx, vt = rvx * tx + rvy * ty;
    final rpt = rpx * ty - rpy * tx, rqt = rqx * ty - rqy * tx;
    var jt = -vt / (ip + iq + rpt * rpt * iIp + rqt * rqt * iIq);
    final lim = Phys.mub * j;
    jt = max(-lim, min(lim, jt));
    app(jt * tx, jt * ty);
  }

  /// Whether the segment (x0, y0)–(x1, y1) meets the rectangle [r].
  static bool segHits(double x0, double y0, double x1, double y1, List<double> r) {
    var t0 = 0.0, t1 = 1.0;
    final d = [x1 - x0, y1 - y0], o = [x0, y0];
    for (var k = 0; k < 2; k++) {
      if (d[k].abs() < 1e-9) {
        if (o[k] < r[k] || o[k] > r[k + 2]) return false;
        continue;
      }
      var a = (r[k] - o[k]) / d[k], b = (r[k + 2] - o[k]) / d[k];
      if (a > b) (a, b) = (b, a);
      t0 = max(t0, a);
      t1 = min(t1, b);
      if (t0 > t1) return false;
    }
    return true;
  }

  /// Whether [b] has left the screen, and a tower's shadow with it.
  bool offstage(Mass b) {
    final x = b.x + b.ox, y = b.y + b.oy, r = sqrt(b.hw * b.hw + b.hh * b.hh);
    if (x + r > 0 && x - r < vw && y + r > 0 && y - r < vh) return false;
    if (b.glass == null) return true;
    final l = lamp;
    if (l == null) return true;
    if (sqrt((x - vw / 2) * (x - vw / 2) + (y - vh / 2) * (y - vh / 2)) > 2 * (l.rh + sqrt(vw * vw + vh * vh))) return true;
    final hl = l.z, h = p.h;
    final f = hl > h ? h / (hl - h) : 1e3, pad = r + l.lamp * h / hl;
    return !segHits(x, y, x + (x - l.x) * f, y + (y - l.y) * f, [-pad, -pad, vw + pad, vh + pad]);
  }

  void release(Mass m, List<Mass> all) {
    if (m.mode != 3) return;
    m
      ..wait = null
      ..wgrp = null;
    if (m.keep) {
      m
        ..keep = false
        ..mode = 2
        ..ct = 0;
      curlPose(m);
    } else {
      curlFrom(m, null, null, iceT(sqrt((m.x - m.hx0) * (m.x - m.hx0) + (m.y - m.hy0) * (m.y - m.hy0)), m));
    }
  }

  /// Whether [b]'s way home is clear of the bodies it waits for.
  static bool clearOf(Mass b) {
    final ca = cos(b.a).abs(), sa = sin(b.a).abs(), bx = b.hw * ca + b.hh * sa, by = b.hw * sa + b.hh * ca;
    final x0 = min(b.x, b.hx0) - bx, x1 = max(b.x, b.hx0) + bx, y0 = min(b.y, b.hy0) - by, y1 = max(b.y, b.hy0) + by;
    return (b.wait ?? const <Mass>[]).every((w) {
      if (!w.alive || w == b || w.mode == 0) return true;
      final c = cos(w.a).abs(), s = sin(w.a).abs(), ex = w.hw * c + w.hh * s, ey = w.hw * s + w.hh * c;
      return w.x + ex <= x0 || w.x - ex >= x1 || w.y + ey <= y0 || w.y - ey >= y1;
    });
  }

  static bool moving(Iterable<Mass> all) => all.any((b) => b.alive && b.mode != 0);

  /// Advances every live body by [dt] seconds, in substeps short enough that
  /// nothing passes through anything; returns the bodies that left the screen.
  List<Mass> step(double dt, List<Mass> all) {
    var vmax = 0.0, hmin = 1e9;
    for (final b in all) {
      if (b.mode != 0) {
        vmax = max(vmax, sqrt(b.vx * b.vx + b.vy * b.vy) + b.va.abs() * sqrt(b.hw * b.hw + b.hh * b.hh));
        hmin = min(hmin, min(b.hw, b.hh));
      }
    }
    final n = max(1, min(8, (vmax * dt / max(1, 0.5 * hmin)).ceil())), h = dt / n;
    final col = [for (final b in all) if (b.content && b.glass != null) b];
    for (var k = 0; k < n; k++) {
      clock += h;
      for (final b in all) {
        if (b.mode == 2) {
          b.ct += h;
          curlPose(b);
        } else if (b.mode == 1) {
          b.wt += h;
          windStep(b, h);
        } else if (b.mode == 3) {
          final g = b.wgrp ?? [b];
          if (g.every((m) => m.mode != 3 || clearOf(m))) {
            for (final m in g) {
              release(m, all);
            }
          }
        }
      }
      // Collisions on the screen: each body's own space is placed on the
      // viewport for the contact and taken back after.
      final kin = <Mass, List<double>>{};
      for (final b in col) {
        b
          ..x += b.ox
          ..y += b.oy;
      }
      for (var i = 0; i < col.length; i++) {
        for (var j = i + 1; j < col.length; j++) {
          final p = col[i], q = col[j];
          if (p.mode != 1 && q.mode != 1) continue;
          final rr = sqrt(p.hw * p.hw + p.hh * p.hh) + sqrt(q.hw * q.hw + q.hh * q.hh);
          if ((q.x - p.x).abs() > rr || (q.y - p.y).abs() > rr) continue;
          final c = obb(p, q);
          if (c == null) continue;
          if (p.mode != 1 || q.mode != 1) {
            final dyn = p.mode == 1 ? p : q;
            if (dyn.ghost) continue;
            final nx = dyn == p ? c.nx : -c.nx, ny = dyn == p ? c.ny : -c.ny, pv = kin[dyn];
            if (pv != null && pv[0] * nx + pv[1] * ny < 0) {
              dyn.ghost = true;
              continue;
            }
            kin[dyn] = [nx, ny];
          }
          resolve(p, q, c);
        }
      }
      for (final b in col) {
        b
          ..x -= b.ox
          ..y -= b.oy;
      }
      for (final b in all) {
        if (b.mode == 1) {
          b
            ..x += b.vx * h
            ..y += b.vy * h
            ..a += b.va * h;
        }
      }
    }
    final gone = <Mass>[];
    for (final b in all) {
      if (b.mode == 1 && offstage(b)) {
        b
          ..alive = false
          ..mode = 0;
        gone.add(b);
      }
    }
    return gone;
  }
}
