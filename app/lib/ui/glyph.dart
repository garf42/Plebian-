// The icons (docs/design/icons): a 24 grid, stroke 1.8, square caps, mitred
// joins; the gear at 1.6. Each has one meaning (conventions: Icons). And the
// manicule, the nav hand. Drawn from their SVG path data.
import 'dart:math';

import 'package:material_ui/material_ui.dart';

import 'kit.dart';
import 'manicule.dart';

enum Glyph { back, check, chevron, cycle, find, gear, open, pause, play, reply, scan, send, swap, x }

const _d = {
  Glyph.back: 'M20 12H5M11 6l-6 6 6 6',
  Glyph.check: 'M4.5 12.5l5 5L19.5 7',
  Glyph.chevron: 'M6 9l6 6 6-6',
  Glyph.cycle: 'M20 12a8 8 0 1 1-2.34-5.66M20 4v5h-5',
  Glyph.find: 'M10.5 17a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13zM15.5 15.5L20 20',
  Glyph.gear: 'M18.76 10.19 L21.51 10.66 L21.51 13.34 L18.76 13.81 L18.06 15.50 L19.67 17.78 L17.78 19.67 L15.50 18.06 '
      'L13.81 18.76 L13.34 21.51 L10.66 21.51 L10.19 18.76 L8.50 18.06 L6.22 19.67 L4.33 17.78 L5.94 15.50 L5.24 13.81 '
      'L2.49 13.34 L2.49 10.66 L5.24 10.19 L5.94 8.50 L4.33 6.22 L6.22 4.33 L8.50 5.94 L10.19 5.24 L10.66 2.49 L13.34 2.49 '
      'L13.81 5.24 L15.50 5.94 L17.78 4.33 L19.67 6.22 L18.06 8.50Z',
  Glyph.open: 'M7 17L17 7M9 7h8v8',
  Glyph.pause: 'M8 5v14M16 5v14',
  Glyph.play: 'M7 4.5l12 7.5-12 7.5z',
  Glyph.reply: 'M9 14l-5-5 5-5M4 9h10a6 6 0 0 1 6 6v5',
  Glyph.scan: 'M4 9V4h5M15 4h5v5M20 15v5h-5M9 20H4v-5',
  Glyph.send: 'M12 20V5M6 11l6-6 6 6',
  Glyph.swap: 'M4 8h15M15 4l4 4-4 4M20 16H5M9 12l-4 4 4 4',
  Glyph.x: 'M6 6l12 12M18 6L6 18',
};

final _paths = <Glyph, Path>{};

Path glyphPath(Glyph g) => _paths.putIfAbsent(g, () {
      final p = svgPath(_d[g]!);
      if (g == Glyph.gear) p.addOval(Rect.fromCircle(center: const Offset(12, 12), radius: 3.2));
      return p;
    });

/// An SVG path's commands M L H V C Q A Z, absolute and relative.
Path svgPath(String d) {
  final p = Path();
  final tok = RegExp(r'[MLHVCQAZmlhvcqaz]|-?(?:\d+\.?\d*|\.\d+)(?:e-?\d+)?').allMatches(d).map((m) => m.group(0)!).toList();
  var i = 0, cmd = 'M';
  var x = 0.0, y = 0.0, sx = 0.0, sy = 0.0;
  double n() => double.parse(tok[i++]);
  bool num() => i < tok.length && !RegExp(r'^[A-Za-z]$').hasMatch(tok[i]);
  while (i < tok.length) {
    if (!num()) cmd = tok[i++];
    final rel = cmd == cmd.toLowerCase();
    final ox = rel ? x : 0.0, oy = rel ? y : 0.0;
    switch (cmd.toUpperCase()) {
      case 'M':
        x = ox + n();
        y = oy + n();
        p.moveTo(x, y);
        sx = x;
        sy = y;
        cmd = rel ? 'l' : 'L';
      case 'L':
        x = ox + n();
        y = oy + n();
        p.lineTo(x, y);
      case 'H':
        x = ox + n();
        p.lineTo(x, y);
      case 'V':
        y = oy + n();
        p.lineTo(x, y);
      case 'C':
        final x1 = ox + n(), y1 = oy + n(), x2 = ox + n(), y2 = oy + n();
        x = ox + n();
        y = oy + n();
        p.cubicTo(x1, y1, x2, y2, x, y);
      case 'Q':
        final x1 = ox + n(), y1 = oy + n();
        x = ox + n();
        y = oy + n();
        p.quadraticBezierTo(x1, y1, x, y);
      case 'A':
        final rx = n(), ry = n(), rot = n(), large = n() != 0, sweep = n() != 0;
        x = ox + n();
        y = oy + n();
        p.arcToPoint(Offset(x, y), radius: Radius.elliptical(rx, ry), rotation: rot, largeArc: large, clockwise: sweep);
      case 'Z':
        p.close();
        x = sx;
        y = sy;
    }
  }
  return p;
}

/// An icon, white on a slab unless told otherwise, at 18 (the gear at 15).
class GlyphIcon extends StatelessWidget {
  const GlyphIcon(this.glyph, {super.key, this.color = K.white, this.size});
  final Glyph glyph;
  final Color color;
  final double? size;
  @override
  Widget build(BuildContext context) {
    final s = size ?? (glyph == Glyph.gear ? G.gear : G.icon);
    return SizedBox.square(dimension: s, child: CustomPaint(painter: _GlyphPainter(glyph, color)));
  }
}

class _GlyphPainter extends CustomPainter {
  _GlyphPainter(this.glyph, this.color);
  final Glyph glyph;
  final Color color;
  @override
  void paint(Canvas canvas, Size size) {
    final k = size.width / 24;
    canvas.scale(k);
    canvas.drawPath(
      glyphPath(glyph),
      Paint()
        ..style = PaintingStyle.stroke
        ..strokeWidth = glyph == Glyph.gear ? 1.6 : 1.8
        ..strokeCap = StrokeCap.square
        ..strokeJoin = StrokeJoin.miter
        ..color = color,
    );
  }

  @override
  bool shouldRepaint(_GlyphPainter o) => o.glyph != glyph || o.color != color;
}

final _hand = svgPath(maniculeD)..fillType = PathFillType.evenOdd;
final _box = () {
  final v = maniculeViewBox.split(' ').map(double.parse).toList();
  return Rect.fromLTWH(v[0], v[1], v[2], v[3]);
}();

/// The nav hand, pointing right; mirrored when [flip] is 1 (the nav open).
class Manicule extends StatelessWidget {
  const Manicule({super.key, this.flip = 0});
  final double flip;

  /// 13 high, as wide as its viewBox allows.
  static Size get size => Size(13 * _box.width / _box.height, 13);

  @override
  Widget build(BuildContext context) => SizedBox.fromSize(size: size, child: CustomPaint(painter: _HandPainter(flip)));
}

class _HandPainter extends CustomPainter {
  _HandPainter(this.flip);
  final double flip;
  @override
  void paint(Canvas canvas, Size size) {
    final sx = 1 - 2 * flip;
    canvas.translate(size.width / 2, 0);
    canvas.scale(sx, 1);
    canvas.translate(-size.width / 2, 0);
    final k = min(size.width / _box.width, size.height / _box.height);
    canvas.scale(k);
    canvas.translate(-_box.left, -_box.top);
    canvas.drawPath(_hand, Paint()..color = K.white);
  }

  @override
  bool shouldRepaint(_HandPainter o) => o.flip != flip;
}
