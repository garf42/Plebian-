// The look's math against the reference engine (docs/design/reference/
// app-logic.js): the cushion outline and its shadow radius, and the light of
// the tuned scene. The expected values were computed from the reference's own
// functions for the same inputs. The tuned values are the design reference's
// own defaults, every one (n.app D39).
import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/light.dart';
import 'package:plebian/ui/shape.dart';

void main() {
  test('bulge follows the line between the square and the bubble', () {
    expect(bulgeOf(6), 1.5);
    expect(bulgeOf(16), 2.5);
    expect(bulgeOf(11), 2.0);
    expect(bulgeOf(3), .75);
    expect(bulgeOf(20), 2.5);
  });

  test('the cushion outline matches the reference: corner circles and the shadow radius', () {
    for (final (w, h, r, req) in const [(362.0, 48.0, 16.0, 19.936), (300.0, 60.0, 6.0, 9.834), (112.0, 40.0, 16.0, 18.361), (200.0, 100.0, 11.0, 15.601)]) {
      expect(CushionGeometry.of(Size(w, h), r).req, closeTo(req, 1e-3), reason: '$w × $h r$r');
    }
    // The outline touches each side at its midpoint and dips in by the bulge at the ends.
    final p = CushionGeometry.of(const Size(362, 48), 16).path;
    expect(p.contains(const Offset(181, .5)), isTrue);
    expect(p.contains(const Offset(16, 1)), isFalse);
  });

  test('every tuned value is the design reference\'s default: every prop, by its name', () {
    // The reference's props as its runtime reads them (data-props; a key
    // starting with \$ is the runtime's own, the preview canvas).
    final html = File('../docs/design/reference/App.dc.html').readAsStringSync();
    final attr = RegExp(r'data-props="([^"]*)"').allMatches(html).toList();
    expect(attr, hasLength(1), reason: 'the reference has one set of props');
    final props = jsonDecode(attr.single[1]!.replaceAll('&quot;', '"')) as Map<String, dynamic>;
    final want = {
      for (final MapEntry(:key, :value) in props.entries)
        if (!key.startsWith(r'$')) key: (value as Map)['default'],
    };
    // Look's defaults as kit.dart writes them, every parameter of its constructor.
    final kit = File('lib/ui/kit.dart').readAsStringSync();
    final ctor = RegExp(r'const Look\(\{([^}]*)\}\);').firstMatch(kit)![1]!;
    final params = [for (final p in ctor.split(',')) if (p.trim().isNotEmpty) p.trim()];
    final got = <String, Object>{};
    for (final p in params) {
      final m = RegExp(r'^this\.(\w+) = (true|false|-?[\d.]+)$').firstMatch(p);
      expect(m, isNotNull, reason: 'Look($p) has a default the reference can name');
      got[m![1]!] = switch (m[2]!) { 'true' => true, 'false' => false, final n => num.parse(n) };
    }
    expect(want, hasLength(13), reason: 'the reference tunes 13 values');
    expect(got.keys.toSet(), want.keys.toSet(), reason: 'Look has every prop of the reference and no other');
    for (final k in want.keys) {
      expect(got[k], want[k], reason: '$k: the reference\'s default is ${want[k]}');
    }
  });

  test('at the reference\'s hour, with the day cycle held, the scene is twilight: dark floor, dim slabs, ink shifted', () {
    // 2026-11-30 at the hour 5.25, latitude 1, on the reference canvas, UTC.
    final l = Light.at(DateTime.utc(2026, 11, 30, 12), const Look(cycleDay: false), const Size(390, 844));
    expect(l.illum[0], closeTo(.1372, 2e-3));
    expect(l.illum[1], closeTo(.0942, 2e-3));
    expect(l.illum[2], closeTo(.0576, 2e-3));
    expect(l.beta, closeTo(.579, 2e-3));
    final f = l.floor;
    // The reference's floor at the centre: #4E4C56.
    expect(((f.r * 255).round() - 0x4E).abs() + ((f.g * 255).round() - 0x4C).abs() + ((f.b * 255).round() - 0x56).abs(), lessThanOrEqualTo(3));
  });

  test('in every time zone the sun stands highest at the clock\'s noon, to the equation of time', () {
    // The reference places the sun for the zone's own meridian (its
    // longitude the zone's offset in minutes ÷ 4), so the sun is highest at
    // 12:00 on the zone's clock less the equation of time (at most 16 min
    // 33 s, early November). Every quarter-hour offset from UTC−12 to UTC+14,
    // which holds every offset in use, through a clock in that zone (the
    // tests run in UTC).
    for (var o = -12 * 60; o <= 14 * 60; o += 15) {
      final zone = Duration(minutes: o), day = DateTime.utc(2026, 11, 30).subtract(zone);
      var noon = 0, top = -double.infinity;
      for (var m = 0; m < 24 * 60; m++) {
        final l = Light.at(_Zoned(day.add(Duration(minutes: m)), zone), const Look(liveClock: true, cycleDay: false), const Size(390, 844));
        if (l.altitude > top) (top, noon) = (l.altitude, m);
      }
      expect((noon - 12 * 60).abs(), lessThanOrEqualTo(16 + 33 / 60), reason: 'UTC${o < 0 ? '' : '+'}${o / 60}: the sun is highest at ${noon ~/ 60}:${(noon % 60).toString().padLeft(2, '0')}');
    }
  });

  test('the cycling day reaches noon when the sun stands highest, in the zone the app runs in', () {
    // The cycle counts its hours from the zone's own midnight (the
    // reference's setHours(0, 0, 0, 0)) and the sun stands for the zone's
    // meridian, so whatever zone the process runs in the sun is highest at the
    // cycle's 12:00 less the equation of time, on a day the zone's offset does
    // not change (on one that does, the reference's midnight and meridian are
    // an offset apart, and so are the app's). In UTC a midnight or a meridian
    // of the wrong zone does not show: CI runs this test again in the zone
    // farthest from UTC (UTC+14) and in one a quarter-hour off the whole hours
    // (UTC+5:45), and names the offset it set in ZONE_MINUTES: a TZ the
    // platform does not know reads as UTC without a word (app.yml).
    final now = DateTime(2026, 11, 30, 12);
    final set = Platform.environment['ZONE_MINUTES'];
    if (set != null) expect(now.timeZoneOffset.inMinutes, int.parse(set), reason: 'the zone CI set is the one the test runs in');
    var noon = 0.0, top = -double.infinity;
    for (var m = 0; m < 24 * 60; m++) {
      final l = Light.at(now, look, const Size(390, 844), cycle: Duration(microseconds: (m * 60e6 / 1800).round()));
      if (l.altitude > top) (top, noon) = (l.altitude, l.hour);
    }
    expect(((noon - 12) * 60).abs(), lessThanOrEqualTo(16 + 33 / 60), reason: 'UTC${now.timeZoneOffset.isNegative ? '' : '+'}${now.timeZoneOffset.inMinutes / 60}: the sun is highest at the cycle\'s hour ${noon.toStringAsFixed(2)}');
  });

  test('the app holds one look, the constant: no other is made anywhere in its code', () {
    // PlebianApp's default is `look` (test_pushed_pages_test); with no other
    // Look in lib there is none main(), or anything else the app ships, could
    // pass in its place. The class is closed to other libraries and its
    // constructor is a test's alone outside kit.dart (flutter analyze holds
    // both); this reads kit.dart itself too: any constructor, named or torn
    // off, and any subclass, comments aside.
    final made = <String>[];
    for (final f in Directory('lib').listSync(recursive: true).whereType<File>()) {
      if (!f.path.endsWith('.dart')) continue;
      for (final l in f.readAsLinesSync()) {
        final code = l.replaceFirst(RegExp(r'//.*$'), '');
        if (RegExp(r'\bLook\s*[.(]|\b(extends|implements)\s+Look\b').hasMatch(code)) made.add('${f.path}: ${l.trim()}');
      }
    }
    expect(made, ['lib/ui/kit.dart: const Look({', 'lib/ui/kit.dart: const look = Look();']);
  });

  test('the sun at noon is high in the south', () {
    final (alt, az) = astro(DateTime.utc(2026, 11, 30, 12).millisecondsSinceEpoch, 1, 0);
    expect(alt * 180 / pi, closeTo(67.15, .5));
    expect(az * 180 / pi, closeTo(186.8, .5));
  });

  test('the look is defined once: no screen picks its own colour, size or face', () {
    final own = RegExp(r'Color\(0x|Color\.fromRGBO|fontSize:|fontFamily:|FontWeight\.w[5-9]|FontStyle\.italic');
    final offenders = <String>[];
    for (final f in Directory('lib/ui').listSync().whereType<File>()) {
      if (f.path.endsWith('kit.dart') || f.path.endsWith('light.dart')) continue; // where the tokens are
      for (final (i, l) in f.readAsLinesSync().indexed) {
        if (own.hasMatch(l)) offenders.add('${f.path}:${i + 1}: ${l.trim()}');
      }
    }
    expect(offenders, isEmpty);
  });

  test('stamps: 24-hour time first, then the date', () {
    final t = DateTime(2026, 11, 15, 7, 2);
    expect(stamp(t), '07:02 · Sun Nov 15');
    expect(hmDow(t), '07:02 · Sun');
    expect(hm(t), '07:02');
  });
}

/// An instant as a clock in another time zone reads it.
class _Zoned implements DateTime {
  _Zoned(this.utc, this.timeZoneOffset);
  final DateTime utc;
  @override
  final Duration timeZoneOffset;
  DateTime get _wall => utc.add(timeZoneOffset);
  @override
  int get millisecondsSinceEpoch => utc.millisecondsSinceEpoch;
  @override
  int get year => _wall.year;
  @override
  int get month => _wall.month;
  @override
  int get day => _wall.day;
  @override
  dynamic noSuchMethod(Invocation i) => super.noSuchMethod(i);
}
