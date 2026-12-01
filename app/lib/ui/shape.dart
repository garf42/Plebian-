// The cushion outline every square and bubble takes (conventions: Shapes), and
// the glass box: a cushion filled with its kind's colour that sweeps to a new
// colour and morphs its corners when its status changes (conventions: Motion).
// Port of docs/design/reference/app-logic.js bulgeOf and cushion.
import 'dart:math';
import 'dart:ui' show lerpDouble;

import 'package:material_ui/material_ui.dart';

import 'kit.dart';

/// Square radius and bulge; bubble radius and bulge.
const square = 6.0, bubble = 16.0;
const _sqBulge = 1.5, _bubBulge = 2.5;

/// The side bulge for a corner radius: linear between (6, 1.5) and (16, 2.5),
/// r × 1.5 / 6 below 6, held at 2.5 above 16.
double bulgeOf(double r) {
  if (r <= 0) return 0;
  if (r <= square) return _sqBulge * r / square;
  return min(_bubBulge, _sqBulge + (r - square) * (_bubBulge - _sqBulge) / (bubble - square));
}

class _Corner {
  _Corner(this.c, this.pt, this.ps);
  final Offset c, pt, ps;
}

class CushionGeometry {
  CushionGeometry._(this.path, this.req);
  final Path path;

  /// The plain corner radius with the same 45° reach, for shadows.
  final double req;

  static final _cache = <(int, int, int), CushionGeometry>{};

  /// The outline filling a w × h box with corner radius [r0].
  static CushionGeometry of(Size size, double r0) {
    final key = ((size.width * 10).round(), (size.height * 10).round(), (r0 * 100).round());
    final hit = _cache.remove(key);
    if (hit != null) return _cache[key] = hit;
    final g = _build(size.width, size.height, r0);
    _cache[key] = g;
    if (_cache.length > 256) _cache.remove(_cache.keys.first);
    return g;
  }

  static CushionGeometry _build(double w, double h, double r0) {
    final s = bulgeOf(r0);
    final r = max(0.0, min(r0, min(w, h) / 2 - s - 0.01));
    final path = Path();
    if (w <= 0 || h <= 0) return CushionGeometry._(path, r);
    if (s < 0.01) {
      path.addRRect(RRect.fromRectAndRadius(Rect.fromLTWH(0, 0, w, h), Radius.circular(r)));
      return CushionGeometry._(path, r);
    }
    final rt = (w * w / 4 + s * s) / (2 * s), rs = (h * h / 4 + s * s) / (2 * s);
    _Corner corner(double sx, double sy) {
      final ct = Offset(w / 2, h / 2 + sy * (h / 2 - rt)), cs = Offset(w / 2 + sx * (w / 2 - rs), h / 2);
      final d1 = rt - r, d2 = rs - r, dx = cs.dx - ct.dx, dy = cs.dy - ct.dy, dd = sqrt(dx * dx + dy * dy);
      final a = (d1 * d1 - d2 * d2 + dd * dd) / (2 * dd), hh = sqrt(max(0, d1 * d1 - a * a));
      final mx = ct.dx + a * dx / dd, my = ct.dy + a * dy / dd;
      final c1 = Offset(mx + hh * dy / dd, my - hh * dx / dd), c2 = Offset(mx - hh * dy / dd, my + hh * dx / dd);
      final c = (sx * c1.dx + sy * c1.dy) > (sx * c2.dx + sy * c2.dy) ? c1 : c2;
      return _Corner(c, ct + (c - ct) * (rt / d1), cs + (c - cs) * (rs / d2));
    }

    final tl = corner(-1, -1), tr = corner(1, -1), br = corner(1, 1), bl = corner(-1, 1);
    void side(double radius, Offset p) => path.arcToPoint(p, radius: Radius.circular(radius));
    void cr(Offset p) => r > 0.01 ? path.arcToPoint(p, radius: Radius.circular(r)) : path.lineTo(p.dx, p.dy);
    path.moveTo(tl.pt.dx, tl.pt.dy);
    side(rt, tr.pt);
    cr(tr.ps);
    side(rs, br.ps);
    cr(br.pt);
    side(rt, bl.pt);
    cr(bl.ps);
    side(rs, tl.ps);
    cr(tl.pt);
    path.close();
    final req = max(0.0, (tl.c.distance - r) / (sqrt2 - 1));
    return CushionGeometry._(path, req);
  }
}

/// The cushion as a ShapeBorder, so clips, ink and decorations follow it.
class Cushion extends OutlinedBorder {
  const Cushion(this.radius, {super.side});
  final double radius;

  Path _at(Rect rect) => CushionGeometry.of(rect.size, radius).path.shift(rect.topLeft);

  @override
  EdgeInsetsGeometry get dimensions => EdgeInsets.all(side.width);
  @override
  Path getInnerPath(Rect rect, {TextDirection? textDirection}) => _at(rect.deflate(side.width));
  @override
  Path getOuterPath(Rect rect, {TextDirection? textDirection}) => _at(rect);
  @override
  bool get preferPaintInterior => true;
  @override
  void paintInterior(Canvas canvas, Rect rect, Paint paint, {TextDirection? textDirection}) => canvas.drawPath(_at(rect), paint);
  @override
  void paint(Canvas canvas, Rect rect, {TextDirection? textDirection}) {
    if (side.style == BorderStyle.none || side.width == 0) return;
    canvas.drawPath(_at(rect.deflate(side.width / 2)), side.toPaint());
  }

  @override
  Cushion scale(double t) => Cushion(radius * t, side: side.scale(t));
  @override
  Cushion copyWith({BorderSide? side}) => Cushion(radius, side: side ?? this.side);
  @override
  ShapeBorder? lerpFrom(ShapeBorder? a, double t) => a is Cushion ? Cushion(lerpDouble(a.radius, radius, t)!, side: BorderSide.lerp(a.side, side, t)) : super.lerpFrom(a, t);
  @override
  ShapeBorder? lerpTo(ShapeBorder? b, double t) => b is Cushion ? Cushion(lerpDouble(radius, b.radius, t)!, side: BorderSide.lerp(side, b.side, t)) : super.lerpTo(b, t);
  @override
  bool operator ==(Object other) => other is Cushion && other.radius == radius && other.side == side;
  @override
  int get hashCode => Object.hash(radius, side);
}

/// Every glass box on view, for the light and the motion: each body says what
/// it is (its kind, so it is lit and casts its tower's shadow), who it is (its
/// identity, the same on every page it appears on), whether it is nested in
/// another box, its current corner radius, and where it is (read from its
/// render box when asked). Bodies join while they are built and leave when
/// disposed; whatever draws from the scene reads it each frame.
class Scene {
  final _bodies = <GlassBody>{};
  Iterable<GlassBody> get bodies => _bodies;
  void _add(GlassBody b) => _bodies.add(b);
  void _remove(GlassBody b) => _bodies.remove(b);
}

/// One glass box in the [Scene].
abstract class GlassBody {
  Kind get kind;

  /// Its identity (the reference's data-key): a box on two pages with the same
  /// id is the same body. Null for boxes nothing animates by name.
  String? get id;

  /// Inside another box (the reference's data-shape): lit, but no tower of its own.
  bool get nested;

  /// The corner radius drawn now (mid-morph included).
  double get radius;

  /// Where it is on the screen, in logical pixels; null while it has no size.
  Rect? get rect;
}

/// Provides the one [Scene] every glass box below registers with.
class SceneScope extends InheritedWidget {
  const SceneScope({super.key, required this.scene, required super.child});
  final Scene scene;
  static Scene? of(BuildContext c) => c.dependOnInheritedWidgetOfExactType<SceneScope>()?.scene;
  @override
  bool updateShouldNotify(SceneScope old) => old.scene != scene;
}

/// Marks what is inside a glass box, so a box knows it is nested.
class _InGlass extends InheritedWidget {
  const _InGlass({required super.child});
  @override
  bool updateShouldNotify(_InGlass old) => false;
}

/// A glass box: settled records are squares, anything still open is a bubble.
/// When its kind changes the new colour sweeps in from the left over T while
/// the corners morph between bubble and square.
class Glass extends StatefulWidget {
  const Glass({super.key, required this.kind, this.open = false, this.padding = EdgeInsets.zero, this.radius, this.height, this.id, required this.child});
  final Kind kind;
  final bool open;
  final EdgeInsets padding;
  final double? radius, height;

  /// The box's identity in the [Scene].
  final String? id;
  final Widget child;

  double get target => radius ?? (open ? bubble : square);

  @override
  State<Glass> createState() => _GlassState();
}

class _GlassState extends State<Glass> with TickerProviderStateMixin implements GlassBody {
  late final _sweep = AnimationController(vsync: this, value: 1);
  late final _morph = AnimationController(vsync: this, value: 1);
  Color? _old;
  late double _from = widget.target;
  Scene? _scene;
  bool _nested = false;

  @override
  Kind get kind => widget.kind;
  @override
  String? get id => widget.id;
  @override
  bool get nested => _nested;
  @override
  double get radius => lerpDouble(_from, widget.target, Curves.ease.transform(_morph.value))!;
  @override
  Rect? get rect {
    final box = context.findRenderObject();
    if (box is! RenderBox || !box.hasSize || !box.attached) return null;
    return box.localToGlobal(Offset.zero) & box.size;
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _nested = context.getInheritedWidgetOfExactType<_InGlass>() != null;
    final s = SceneScope.of(context);
    if (s != _scene) {
      _scene?._remove(this);
      _scene = s?.._add(this);
    }
  }

  @override
  void didUpdateWidget(Glass old) {
    super.didUpdateWidget(old);
    final t = M.t(context);
    if (old.kind != widget.kind) {
      _old = old.kind.color;
      _sweep
        ..duration = t
        ..forward(from: 0);
    }
    if (old.target != widget.target) {
      _from = lerpDouble(_from, old.target, Curves.ease.transform(_morph.value))!;
      _morph
        ..duration = t
        ..forward(from: 0);
    }
  }

  @override
  void dispose() {
    _scene?._remove(this);
    _sweep.dispose();
    _morph.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => AnimatedBuilder(
        animation: Listenable.merge([_sweep, _morph]),
        builder: (_, child) {
          final r = radius;
          return CustomPaint(
            painter: GlassPainter(widget.kind.color, _sweep.isAnimating ? _old : null, M.sweep.transform(_sweep.value), r),
            child: ClipPath(
              clipper: ShapeBorderClipper(shape: Cushion(r)),
              child: Padding(padding: widget.padding, child: child),
            ),
          );
        },
        child: _InGlass(child: widget.height == null ? widget.child : SizedBox(height: widget.height, child: widget.child)),
      );
}

class GlassPainter extends CustomPainter {
  GlassPainter(this.color, this.old, this.e, this.r);
  final Color color;
  final Color? old;
  final double e, r;

  @override
  void paint(Canvas canvas, Size size) {
    final path = CushionGeometry.of(size, r).path;
    canvas.drawPath(path, Paint()..color = color);
    if (old != null && e < 1) {
      canvas.save();
      canvas.clipPath(path);
      canvas.drawRect(Rect.fromLTRB(size.width * e, 0, size.width, size.height), Paint()..color = old!);
      canvas.restore();
    }
  }

  @override
  bool shouldRepaint(GlassPainter o) => o.color != color || o.old != old || o.e != e || o.r != r;
}
