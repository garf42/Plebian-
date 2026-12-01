// The real sun and the light it gives the scene (conventions: Light and
// material): solar position for the hour and latitude, daylight, twilight and
// moonlight, exposure and white balance, the ink shift in low light, the lit
// floor and the lit slabs. Port of docs/design/reference/app-logic.js astro,
// lightParams, inkFns and the base layer of barLight; the constants are the
// reference's (their sources are listed in build/gaps.md G051).
import 'dart:math';
import 'dart:ui' as ui;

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
  Light._(this.illum, this.sc, this.sk, this.beta, this.lzc, this.sun);
  final V3 illum, sc, sk;
  final double beta, lzc;

  /// The lamp: x, y on the screen and its height.
  final (double, double, double) sun;

  static V3 _v(double Function(int) f) => [f(0), f(1), f(2)];
  static double _lum(V3 v) => 0.2126 * v[0] + 0.7152 * v[1] + 0.0722 * v[2];
  static double _ss(double a, double b, double x) {
    final t = ((x - a) / (b - a)).clamp(0.0, 1.0);
    return t * t * (3 - 2 * t);
  }

  /// The light for [now] under the tuned [look] on a [view]-sized screen.
  factory Light.at(DateTime now, Look look, Size view) {
    var ms = now.millisecondsSinceEpoch;
    final midnight = DateTime(now.year, now.month, now.day).millisecondsSinceEpoch;
    // shortcut: the day cycle is drawn at its 05:00 start; running it needs a
    // ticking scene (stage 3 of the redesign).
    if (look.dayCycle) {
      ms = midnight + 5 * 3600000;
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
    return Light._(illum, sc, sk, beta, lzc, sun);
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

/// The scene's light, computed once where the screen size is known.
class LightScope extends InheritedWidget {
  const LightScope({super.key, required this.light, required super.child});
  final Light light;

  static Light of(BuildContext c) =>
      c.dependOnInheritedWidgetOfExactType<LightScope>()?.light ??
      Light.at(DateTime.now(), look, MediaQuery.maybeSizeOf(c) ?? const Size(390, 844));

  @override
  bool updateShouldNotify(LightScope old) => old.light != light;
}
