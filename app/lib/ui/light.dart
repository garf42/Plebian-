// The real sun and the light it gives the scene (conventions: Light and
// material): solar position for the hour and latitude, daylight, twilight and
// moonlight, exposure and white balance, the ink shift in low light, the lit
// floor and the lit slabs; each glass kind's absorption, equalised in OKLab so
// no colour casts a louder shadow; the light that comes through a tower's
// walls onto its face (Fresnel) and onto the slabs, blocked by neighbouring
// towers. Port of docs/design/reference/app-logic.js astro, lightParams,
// inkFns, kindAbs, occ, wallLight, glow and barLight; the constants are the
// reference's, uncited there too (build/gaps.md G051).
import 'dart:math';
import 'dart:ui' as ui;

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';

import 'kit.dart';

/// Solar altitude and azimuth (radians; azimuth 0 = north, east positive) by the
/// USNO approximate solar coordinates.
(double, double) astro(int ms, double lat, double lon) {
  const rad = pi / 180;
  final d = ms / 86400000 + 2440587.5 - 2451545.0;
  final eps = (23.439 - 0.0000004 * d) * rad;
  final gmst = (((18.697374558 + 24.06570982441908 * d) % 24) + 24) % 24;
  final lst = gmst * 15 + lon;
  final phi = lat * rad;
  final g = (357.529 + 0.98560028 * d) * rad;
  final ls = (280.459 + 0.98564736 * d + 1.915 * sin(g) + 0.020 * sin(2 * g)) * rad;
  final ra = atan2(cos(eps) * sin(ls), cos(ls)), dec = asin(sin(eps) * sin(ls));
  final h = lst * rad - ra;
  final alt = asin(sin(phi) * sin(dec) + cos(phi) * cos(dec) * cos(h));
  final az = atan2(-cos(dec) * sin(h), sin(dec) * cos(phi) - cos(dec) * cos(h) * sin(phi));
  return (alt, (az + 2 * pi) % (2 * pi));
}

typedef V3 = List<double>;

/// The light of the scene at one moment.
class Light {
  Light._(this.illum, this.sc, this.sk, this.beta, this.lzc, this.sun, this.look, this.hour, this.altitude);
  final V3 illum, sc, sk;
  final double beta, lzc;

  /// The tuned settings it was computed under.
  final Look look;

  /// The hour of the day it lights (0 to 24).
  final double hour;

  /// The sun's refracted altitude in degrees, which picks the light's regime.
  final double altitude;

  /// The clock the light reads its day and hour from. A test pins the day:
  /// the sun's path moves with the date.
  @visibleForTesting
  static DateTime Function() clock = DateTime.now;

  /// The light at the clock's instant.
  factory Light.now(Look look, Size view, {Duration cycle = Duration.zero}) => Light.at(clock(), look, view, cycle: cycle);

  /// Tower height, the lamp's size, glass opacity and shadow colour (0..1).
  double get h => look.towerHeight;
  double get lamp => look.lampSize;
  double get opq => (look.glassOpacity / 100).clamp(0.0, 1.0);
  double get chroma => max(0, look.shadowColor / 100);

  /// Direct light on the ground at albedo 0.838 (the reference's Kd).
  V3 get kd => _v((k) => 0.838 * sc[k]);

  /// The lamp: x, y on the screen and its height.
  final (double, double, double) sun;

  static V3 _v(double Function(int) f) => [f(0), f(1), f(2)];
  static double _lum(V3 v) => 0.2126 * v[0] + 0.7152 * v[1] + 0.0722 * v[2];
  static double _ss(double a, double b, double x) {
    final t = ((x - a) / (b - a)).clamp(0.0, 1.0);
    return t * t * (3 - 2 * t);
  }

  /// The light for [now] under the tuned [look] on a [view]-sized screen;
  /// with the day cycle on, [cycle] is how long it has run (a day passes in
  /// 48 s, from 05:00).
  factory Light.at(DateTime now, Look look, Size view, {Duration cycle = Duration.zero}) {
    var ms = now.millisecondsSinceEpoch;
    final midnight = DateTime(now.year, now.month, now.day).millisecondsSinceEpoch;
    if (look.cycleDay) {
      ms = midnight + ((cycle.inMicroseconds / 1000 * 1800 + 5 * 3600000) % 86400000).round();
    } else if (!look.liveClock) {
      ms = midnight + (look.hour * 3600000).round();
    }
    final (alt, az) = astro(ms, look.latitude, now.timeZoneOffset.inMinutes / 4);
    const deg = 180 / pi;
    double refr(double h) => h > -1 ? h + 1.02 / tan((h + 10.3 / (h + 5.11)) / deg) / 60 : h;
    double am(double h) => 1 / (sin(max(h, 0) / deg) + 0.50572 * pow(max(h, 0) + 6.07995, -1.6364));
    const tR = [0.040, 0.097, 0.243], tA = [0.076, 0.100, 0.134], e0 = 128000.0;
    V3 ext(double hh) {
      final m = am(hh);
      return _v((k) => exp(-(tR[k] + tA[k]) * m));
    }

    double share(double hh) {
      final m = am(hh), sn = sin(hh / deg), e = ext(hh);
      final d = _lum(_v((k) => e0 * e[k] * sn));
      final sy = _lum(_v((k) => 0.4 * e0 * sn * (1 - exp(-tR[k] * m))));
      return d / (d + sy);
    }

    final hT = look.towerHeight, rh = look.sunDistance;
    final vw = view.width, vh = view.height;
    final hl = hT * (0.5 + rh / sqrt(vw * vw + vh * vh));
    final thL = atan2(hl, rh) * deg, lzc = hl / sqrt(rh * rh + hl * hl);
    final h = refr(alt * deg), m = am(h), sh = sin(max(h, 0) / deg), e = ext(h);
    final ds = _v((k) => h > 0 ? e0 * e[k] * sh : 0);
    final sk0 = _v((k) => h > 0 ? 0.4 * e0 * sh * (1 - exp(-tR[k] * m)) : 0);
    double tw = 0;
    if (h >= 6) {
      tw = 0;
    } else if (h >= 0) {
      tw = 500 * (1 - h / 6);
    } else if (h >= -6) {
      tw = pow(10, 2.7 + 0.44 * h).toDouble();
    } else if (h >= -18) {
      tw = pow(10, 0.06 + 0.28 * (h + 6)).toDouble();
    }
    const twc = [0.55, 0.70, 1.0], moon = 0.27, mc = [1.0, 0.96, 0.88];
    final twY = _lum(twc);
    final eL = ext(thL), lL = _lum(eL), cL = _v((k) => eL[k] / lL);
    final ac = _v((k) => sk0[k] + tw * twc[k] / twY + 0.0005);
    final kc = _v((k) => ds[k] + tw * cL[k] + moon * mc[k]);
    final i = _v((k) => ds[k] + ac[k] + moon * mc[k]);
    final y = max(_lum(i), 1e-6);
    final wb = _v((k) => min(2.5, max(0.4, pow(y / max(i[k], 1e-9), 0.7).toDouble())));
    final yt = 0.03 + 0.808 * pow(_ss(-1.5, 3.0, log(y) / ln10), 1.6);
    double lst(double v) => v > 0.008856 ? 116 * pow(v, 1 / 3) - 16 : 903.3 * v;
    double linv(double l) => l > 8 ? pow((l + 16) / 116, 3).toDouble() : l / 903.3;
    final gap = lst(0.838) - lst((1 - share(thL)) * 0.838);
    final kap = max(share(max(h, thL)), 1 - linv(max(0, lst(yt) - gap)) / yt);
    V3 nrm(V3 v) {
      final w = _v((k) => v[k] * wb[k]);
      final l = max(_lum(w), 1e-12);
      return _v((k) => w[k] / l);
    }

    final ck = nrm(kc), ca = nrm(ac);
    final sc = _v((k) => ck[k] * kap * yt / (0.838 * lzc));
    final sk = _v((k) => ca[k] * (1 - kap) * yt / 0.838);
    final illum = _v((k) => yt * (kap * ck[k] + (1 - kap) * ca[k]) / 0.838);
    final beta = 1 - _ss(-2, 0.6, log(0.838 * y / pi) / ln10);
    final sun = (vw / 2 + rh * sin(az), vh / 2 - rh * cos(az), hl);
    return Light._(illum, sc, sk, beta, lzc, sun, look, (ms - midnight) / 3600000, h);
  }

  /// The ink shift in low light: toward a blue-tinted grey of scotopic luminance.
  V3 pk(V3 c) {
    const bt = [0.7062, 0.9899, 1.9656];
    final ys = max(0.0, -0.0715 * c[0] + 0.6447 * c[1] + 0.4267 * c[2]);
    return _v((k) => c[k] + (ys * bt[k] - c[k]) * beta);
  }

  static V3 lin(Color c) => _v((k) => pow([c.r, c.g, c.b][k], 2.2).toDouble());
  static Color enc(V3 v) => Color.fromARGB(255, for0(v[0]), for0(v[1]), for0(v[2]));
  static int for0(double v) => (255 * pow(v.clamp(0.0, 1.0), 1 / 2.2)).round();

  /// The ground under every box: albedo 0.838 lit by sun and sky.
  Color get floor => enc(pk(_v((k) => 0.838 * (sc[k] * lzc + sk[k]))));

  /// A slab stop as the scene lights it.
  Color slabStop(Color c) {
    final l = lin(c);
    return enc(pk(_v((k) => l[k] * illum[k])));
  }

  /// The slab's 125° gradient over [r], lit.
  ui.Shader slab(Rect r) {
    const ang = 125 * pi / 180;
    final dx = sin(ang), dy = -cos(ang);
    final len = (r.width * dx).abs() + (r.height * dy).abs();
    final d = Offset(dx, dy) * (len / 2);
    return ui.Gradient.linear(r.center - d, r.center + d, [for (final s in K.slabStops) slabStop(s)], K.slabAt);
  }
}

/// A rectangle as the light reads it: left, top, right, bottom.
typedef Box4 = List<double>;

/// A glass tower in the light: where it stands and what its glass absorbs.
typedef Tower = ({Box4 r, V3 a});

const _pal = {
  Kind.clear: [0xF5, 0xF5, 0xF5],
  Kind.blue: [0xCC, 0xE3, 0xF1],
  Kind.green: [0xCC, 0xF4, 0xDD],
  Kind.yellow: [0xFE, 0xFF, 0xC8],
  Kind.red: [0xFF, 0xC0, 0xB4],
  // The owner's words and what is being operated share the vivid hue.
  Kind.orange: [0xFF, 0x66, 0x00],
  Kind.vivid: [0xFF, 0x66, 0x00],
};

V3 _lin8(List<int> c) => [for (final v in c) pow(v / 255, 2.2).toDouble()];

V3 _oklab(List<int> c) {
  final l = _lin8(c);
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

V3 _unlab(double l0, double a, double b) {
  final l = pow(l0 + 0.3963377774 * a + 0.2158037573 * b, 3), m = pow(l0 - 0.1055613458 * a - 0.0638541728 * b, 3), s = pow(l0 - 0.0894841775 * a - 1.2914855480 * b, 3);
  return [
    4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
    -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
    -0.0041960863 * l - 0.7034186147 * m + 1.7076147010 * s,
  ];
}

final _abs = <(Kind, double), V3>{};

/// What a glass kind absorbs per px of path (kindAbs): clear glass passes the
/// clear colour; every coloured glass is tuned so its transmitted tint has the
/// OKLab lightness and chroma of the mean of the blue and green glass, at its
/// own hue, so no colour casts a louder shadow than another.
V3 absorption(Kind kind, double h) => _abs.putIfAbsent((kind, h), () {
      final V3 t;
      if (kind == Kind.clear) {
        t = _lin8(_pal[Kind.clear]!);
      } else {
        final g = [_oklab(_pal[Kind.blue]!), _oklab(_pal[Kind.green]!)];
        final lg = (g[0][0] + g[1][0]) / 2, cg = (sqrt(g[0][1] * g[0][1] + g[0][2] * g[0][2]) + sqrt(g[1][1] * g[1][1] + g[1][2] * g[1][2])) / 2;
        final o = _oklab(_pal[kind]!), hue = atan2(o[2], o[1]);
        t = _unlab(lg, cg * cos(hue), cg * sin(hue));
      }
      return [for (final v in t) -log(min(1, max(v, 1e-4))) / h];
    });

/// What passes from [p] along [l] through the towers other than [self], up to
/// the towers' height (occ).
V3 occ(V3 p, V3 l, int self, double h, List<Tower> els, double opq) {
  final t = [1.0, 1.0, 1.0];
  for (var k = 0; k < els.length; k++) {
    if (k == self) continue;
    final r = els[k].r;
    var t0 = 1e-3, t1 = (h - p[2]) / l[2];
    for (var d = 0; d < 2 && t1 > t0; d++) {
      final o = p[d], v = l[d];
      if (v.abs() < 1e-9) {
        if (o < r[d] || o > r[d + 2]) t1 = -1;
        continue;
      }
      var a = (r[d] - o) / v, b = (r[d + 2] - o) / v;
      if (a > b) (a, b) = (b, a);
      t0 = max(t0, a);
      t1 = min(t1, b);
    }
    if (t1 > t0) {
      for (var c = 0; c < 3; c++) {
        t[c] *= 1 - opq * (1 - 0.84 * exp(-els[k].a[c] * (t1 - t0)));
      }
    }
  }
  return t;
}

/// The light through one pair of a box's walls (the x walls for ax 0, the y
/// walls for 1): the wall facing the lamp, sampled at 12 points half the
/// tower's height up, refracted at crown glass (n 1.5168) and blocked by the
/// other towers.
typedef Wall = ({V3 acc, double da, bool near, double span});

Wall? wallLight(Box4 r, int ax, V3 s, double h, int self, List<Tower> els, double opq) {
  const n = 1.5168, samples = 12;
  final lo = r[ax], hi = r[ax + 2], blo = r[1 - ax], bhi = r[3 - ax];
  final near = s[ax] > (lo + hi) / 2, wpos = near ? hi : lo, sg = near ? 1 : -1;
  final acc = [0.0, 0.0, 0.0];
  var da = 0.0, dn = 0;
  // Only towers whose footprint meets a sample's path to the lamp (up to the
  // towers' height) can block it; the rest are left out before sampling.
  final reach = <Tower>[];
  {
    final x0 = ax == 0 ? wpos : blo, x1 = ax == 0 ? wpos : bhi, y0 = ax == 0 ? blo : wpos, y1 = ax == 0 ? bhi : wpos;
    final f = s[2] > h / 2 ? (h / 2) / (s[2] - h / 2) : 0.0;
    final ex = [x0, x1, x0 + (s[0] - x0) * f, x1 + (s[0] - x1) * f], ey = [y0, y1, y0 + (s[1] - y0) * f, y1 + (s[1] - y1) * f];
    final bx0 = ex.reduce(min), bx1 = ex.reduce(max), by0 = ey.reduce(min), by1 = ey.reduce(max);
    for (var k = 0; k < els.length; k++) {
      final o = els[k].r;
      if (k == self || o[2] < bx0 || o[0] > bx1 || o[3] < by0 || o[1] > by1) continue;
      reach.add(els[k]);
    }
  }
  for (var j = 0; j < samples; j++) {
    final b = blo + (j + 0.5) / samples * (bhi - blo);
    final p = ax == 1 ? [b, wpos, h / 2] : [wpos, b, h / 2];
    final v = [s[0] - p[0], s[1] - p[1], s[2] - p[2]];
    final len = sqrt(v[0] * v[0] + v[1] * v[1] + v[2] * v[2]);
    final l = [v[0] / len, v[1] / len, v[2] / len];
    final ci = sg * l[ax];
    if (ci <= 0 || l[2] <= 0) continue;
    final ct = sqrt(max(1e-6, 1 - (1 - ci * ci) / (n * n)));
    final rs = (ci - n * ct) / (ci + n * ct), rp = (n * ci - ct) / (n * ci + ct);
    final w = ci * (1 - 0.5 * (rs * rs + rp * rp)) * l[2] / (n * ct);
    final tr = occ(p, l, -1, h, reach, opq);
    for (var c = 0; c < 3; c++) {
      acc[c] += w * tr[c] / samples;
    }
    da += ct;
    dn++;
  }
  return dn > 0 ? (acc: acc, da: da / dn, near: near, span: hi - lo) : null;
}

/// One layer of light on a face: a gradient from the wall facing the lamp
/// across the box, its stops (colour, px from that wall).
typedef Glow = ({int ax, bool near, List<(Color, double)> stops});

bool sameGlow(List<Glow> a, List<Glow> b) {
  if (a.length != b.length) return false;
  for (var i = 0; i < a.length; i++) {
    if (a[i].ax != b[i].ax || a[i].near != b[i].near || a[i].stops.length != b[i].stops.length) return false;
    for (var j = 0; j < a[i].stops.length; j++) {
      if (a[i].stops[j] != b[i].stops[j]) return false;
    }
  }
  return true;
}

/// Light [g] (encoded 0..1) laid over [a] (encoded 0..1) as one colour with
/// alpha, so it composites to a + g(1 − a) (inkFns over).
Color _over(V3 a, V3 g) {
  final al = max(g[0], max(g[1], g[2]));
  if (al <= 0.5 / 255) return const Color(0x00000000);
  int ch(int k) => (255 * min(1, a[k] + g[k] * (1 - a[k]) / al)).round();
  return Color.fromARGB((al * 255).round(), ch(0), ch(1), ch(2));
}

V3 _s01(V3 c) => [for (final v in c) pow(v.clamp(0.0, 1.0), 1 / 2.2).toDouble()];

/// A colour's channels, encoded, 0..1.
V3 enc01(Color c) => [c.r, c.g, c.b];

/// The face light of a box over [r] (glow): what comes through the walls
/// facing the lamp, fading into the glass by its absorption [al]; [base] is
/// the box's own colour and [self] its own tower (it does not shade itself).
List<Glow> glow(Light light, Box4 r, V3 base, V3 al, int self, List<Tower> els) {
  final s = [light.sun.$1, light.sun.$2, light.sun.$3], h = light.h, kd = light.kd;
  final dep = [for (final a in al) (1 - exp(-a * h)) / (a * h)];
  return [
    for (var ax = 0; ax < 2; ax++)
      if (wallLight(r, ax, s, h, self, els, light.opq) case final wl?)
        (
          ax: ax,
          near: wl.near,
          stops: [
            for (var q = 0; q <= 5; q++)
              (
                _over(base, _s01(light.pk([for (var c = 0; c < 3; c++) kd[c] * wl.acc[c] * dep[c] * exp(-al[c] * (wl.span * q / 5) / wl.da)]))),
                wl.span * q / 5,
              ),
          ],
        ),
  ];
}

/// The slab's colour (linear) at (x, y) inside a w × h slab: its 125° stops,
/// mixed in 8-bit sRGB and then linearised.
V3 _slabAt(double w, double h, double x, double y) {
  const ang = 125 * pi / 180;
  final dx = sin(ang), dy = -cos(ang);
  final len = (w * dx).abs() + (h * dy).abs();
  final t = (((x - w / 2) * dx + (y - h / 2) * dy) / len + 0.5).clamp(0.0, 1.0);
  var i = 0;
  while (i < K.slabAt.length - 2 && t > K.slabAt[i + 1]) {
    i++;
  }
  final u = (t - K.slabAt[i]) / (K.slabAt[i + 1] - K.slabAt[i]);
  final a = enc01(K.slabStops[i]), b = enc01(K.slabStops[i + 1]);
  return [for (var k = 0; k < 3; k++) pow(a[k] + (b[k] - a[k]) * u, 2.2).toDouble()];
}

/// The light through a slab's walls (barLight), over its lit 125° base: one
/// layer per wall pair, nine stops from the wall facing the lamp.
List<Glow> slabGlow(Light light, Box4 r, List<Tower> els) {
  const steps = 8;
  final s = [light.sun.$1, light.sun.$2, light.sun.$3], h = light.h, kd = light.kd, g = light.illum;
  final w = r[2] - r[0], hh = r[3] - r[1];
  final out = <Glow>[];
  for (var ax = 0; ax < 2; ax++) {
    final wl = wallLight(r, ax, s, h, -1, els, light.opq);
    if (wl == null) continue;
    final acc = [0.0, 0.0, 0.0];
    V3? prev;
    final stops = <(Color, double)>[];
    for (var q = 0; q <= steps; q++) {
      final sp = wl.span * q / steps, pos = wl.near ? wl.span - sp : sp;
      final body = _slabAt(w, hh, ax == 1 ? w / 2 : pos, ax == 1 ? pos : hh / 2);
      final al = [for (final v in body) -log(max(v, 1e-3)) / h];
      if (prev != null) {
        for (var k = 0; k < 3; k++) {
          acc[k] += 0.5 * (al[k] + prev[k]) * wl.span / steps;
        }
      }
      prev = al;
      final col = [for (var k = 0; k < 3; k++) kd[k] * wl.acc[k] * (1 - exp(-al[k] * h)) / (al[k] * h) * exp(-acc[k] / wl.da)];
      final bs = _s01(light.pk([for (var k = 0; k < 3; k++) body[k] * g[k]]));
      stops.add((_over(bs, _s01(light.pk(col))), sp));
    }
    out.add((ax: ax, near: wl.near, stops: stops));
  }
  return out;
}

/// Paints [layers] over a box of [size], as CSS stacks background layers (the
/// first on top). Each runs from the wall facing the lamp across the box;
/// stops are in px from that wall.
void paintGlow(Canvas canvas, Size size, List<Glow> layers) {
  for (final g in layers.reversed) {
    final span = g.ax == 0 ? size.width : size.height;
    if (span <= 0 || g.stops.length < 2) continue;
    final from = g.ax == 0 ? Offset(g.near ? size.width : 0, 0) : Offset(0, g.near ? size.height : 0);
    final to = g.ax == 0 ? Offset(g.near ? 0 : size.width, 0) : Offset(0, g.near ? 0 : size.height);
    // CSS mixes stops premultiplied and Skia mixes them straight, so each gap
    // is cut in quarters mixed premultiplied here.
    final colors = <Color>[], at = <double>[];
    for (var i = 0; i < g.stops.length; i++) {
      final (c, p) = g.stops[i];
      if (i > 0) {
        final (c0, p0) = g.stops[i - 1];
        for (var k = 1; k < 4; k++) {
          colors.add(_premixed(c0, c, k / 4));
          at.add(((p0 + (p - p0) * k / 4) / span).clamp(0.0, 1.0));
        }
      }
      colors.add(c);
      at.add((p / span).clamp(0.0, 1.0));
    }
    canvas.drawRect(Offset.zero & size, Paint()..shader = ui.Gradient.linear(from, to, colors, at));
  }
}

Color _premixed(Color a, Color b, double t) {
  final al = a.a + (b.a - a.a) * t;
  if (al <= 0) return const Color(0x00000000);
  double ch(double x, double y) => ((x * a.a + (y * b.a - x * a.a) * t) / al).clamp(0.0, 1.0);
  return Color.from(alpha: al, red: ch(a.r, b.r), green: ch(a.g, b.g), blue: ch(a.b, b.b));
}

/// The scene's light, ticking as the Look says (the Stage provides it). What
/// is lit listens to it and repaints; nothing is rebuilt or laid out when the
/// light moves.
class LightScope extends InheritedWidget {
  const LightScope({super.key, required this.light, required super.child});
  final ValueListenable<Light> light;

  static ValueListenable<Light> of(BuildContext c) =>
      c.dependOnInheritedWidgetOfExactType<LightScope>()?.light ??
      ValueNotifier(Light.now(look, MediaQuery.maybeSizeOf(c) ?? const Size(390, 844)));

  @override
  bool updateShouldNotify(LightScope old) => old.light != light;
}
