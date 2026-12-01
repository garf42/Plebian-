// The cushion outline every square and bubble takes (conventions: Shapes), and
// the glass box: a cushion filled with its kind's colour and lit through its
// walls, that sweeps to a new colour and morphs its corners when its status
// changes, and that moves as a body when the stage moves it (conventions:
// Motion; Light and material). The scene every box joins. Port of
// docs/design/reference/app-logic.js bulgeOf and cushion.
import 'dart:math';
import 'dart:ui' show lerpDouble;

import 'package:flutter/foundation.dart' show ValueListenable;
import 'package:flutter/rendering.dart';
import 'package:material_ui/material_ui.dart';

import 'kit.dart';
import 'light.dart';
import 'motion.dart';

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
/// disposed; the Stage reads the scene after every frame.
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

/// A slab (a circle, the nav pill): lit by the light through its walls.
abstract class SlabBody {
  /// Where it is on the stage; null while it has no size.
  Rect? get rect;
  PageLayer? get layer;
  set glow(List<Glow> g);

  /// The light through its walls, as the stage last computed it.
  ValueListenable<List<Glow>> get lit;
}

/// A page the scene shows: a route's screen (chat, days, a day...). Several
/// widgets may share one (a page's content and its floats). Ranked pages are
/// ordered as the conventions rank them; going up the ranking moves content
/// leftward.
class PageLayer {
  PageLayer(this.route, this.name);
  final Object? route;
  final String name;

  /// Which of its widgets say it is on view.
  final shownBy = <Object, bool>{};
  bool get shown => shownBy.values.any((v) => v);

  /// Still drawn after leaving view, while its boxes are blown off.
  final live = PageLive();

  /// Its route is still on the navigator (false once popped).
  bool Function() onNavigator = () => true;

  static const ranks = {'chat': 1.0, 'cart': 1.5, 'days': 2.0, 'taps': 2.2, 'day': 2.4, 'tasks': 3.0, 'omi': 3.5, 'settings': 4.0, 'archive': 4.5};
  double? get rank => ranks[name];
}

/// Whether a page out of view is still drawn: [value] while its boxes are
/// blown off, [hold] from the frame it leaves view until the stage has looked.
class PageLive extends ChangeNotifier {
  bool value = false, hold = false;
  void set(bool v) {
    final changed = v != value || hold;
    value = v;
    hold = false;
    if (changed) notifyListeners();
  }
}

/// The scene: every glass box and slab built, the pages they are on, and
/// where new items are launched from.
class Scene {
  final _bodies = <GlassState>{};
  final _slabs = <SlabBody>{};
  final _layers = <(Object?, String), PageLayer>{};

  Iterable<GlassBody> get bodies => _bodies;
  Iterable<GlassState> get glass => _bodies;
  Iterable<SlabBody> get slabs => _slabs;
  Iterable<PageLayer> get layers => _layers.values;

  /// Where the next item with an id will launch from, by id: a pose on the
  /// stage (x, y, angle).
  final spawn = <String, (double, double, double)>{};

  /// The stage's box, which floats and the light are placed on.
  RenderBox? stage;

  /// Called when something changed that the stage must look at.
  VoidCallback? onChange;
  void changed() => onChange?.call();

  void _add(GlassState b) {
    _bodies.add(b);
    changed();
  }

  void _remove(GlassState g) {
    _bodies.remove(g);
    final b = g.body, k = g.id;
    // The same item rebuilt in the same frame (a queued message the server
    // confirmed) carries on from here.
    if (k != null && g.moves && b.alive) gone[k] = (g.layer, b.x + b.ox, b.y + b.oy, b.a);
    changed();
  }

  /// Bodies that left the tree this frame, by id: page, pose on the stage.
  final gone = <String, (PageLayer?, double, double, double)>{};

  void addSlab(SlabBody s) {
    _slabs.add(s);
    changed();
  }

  void removeSlab(SlabBody s) => _slabs.remove(s);

  PageLayer layer(Object? route, String name) => _layers.putIfAbsent((route, name), () => PageLayer(route, name));
  void dropLayer(PageLayer l) {
    if (l.shownBy.isEmpty) _layers.remove((l.route, l.name));
  }

  /// The glass with [id] on [layer] (any page when null).
  GlassState? find(String id, {PageLayer? layer}) => _bodies.where((b) => b.id == id && (layer == null || b.layer == layer)).firstOrNull;

  /// Launch the item [id] from where [from] stands now (a sent message leaves the composer).
  void launch(String id, {required String from}) {
    final b = find(from)?.body;
    final st = stage;
    if (b == null || !b.alive || st == null) return;
    spawn[id] = (b.x + b.ox, b.y + b.oy, b.a);
  }

  /// Set by the stage: shrink [host] by [d] px of its height, the boxes below
  /// it rising with it, reporting progress 0..1; [after] once it is done.
  void Function(GlassState host, double d, {void Function(double)? onP, required VoidCallback after})? shrinkBy;
}

/// Provides the one [Scene] every glass box below registers with.
class SceneScope extends InheritedWidget {
  const SceneScope({super.key, required this.scene, required super.child});
  final Scene scene;
  static Scene? of(BuildContext c) => c.dependOnInheritedWidgetOfExactType<SceneScope>()?.scene;
  @override
  bool updateShouldNotify(SceneScope old) => old.scene != scene;
}

/// The page below, and whether what is below floats over it (the composer):
/// a float stands on the screen, not in the page's scroll, and is lit but
/// casts no tower.
class LayerScope extends InheritedWidget {
  const LayerScope({super.key, required this.layer, this.float = false, required super.child});
  final PageLayer layer;
  final bool float;
  static LayerScope? of(BuildContext c) => c.dependOnInheritedWidgetOfExactType<LayerScope>();
  @override
  bool updateShouldNotify(LayerScope old) => old.layer != layer || old.float != float;
}

/// A page's scrolling content: the space its boxes are placed in, so a
/// scroll moves none of them and a reflow moves only what moved.
class Space extends SingleChildRenderObjectWidget {
  const Space({super.key, super.child});
  @override
  RenderObject createRenderObject(BuildContext context) => RenderSpace();
}

class RenderSpace extends RenderProxyBox {}

/// Marks what is inside a glass box, so a box knows it is nested and in which.
class _InGlass extends InheritedWidget {
  const _InGlass({required this.host, required super.child});
  final GlassState host;
  @override
  bool updateShouldNotify(_InGlass old) => old.host != host;
}

/// A glass box: settled records are squares, anything still open is a bubble.
/// When its kind changes the new colour sweeps in from the left over T while
/// the corners morph between bubble and square. On a page it is a body: it
/// moves as the stage moves it, and is lit and casts its tower's shadow.
class Glass extends StatefulWidget {
  const Glass({super.key, required this.kind, this.open = false, this.padding = EdgeInsets.zero, this.radius, this.height, this.id, this.grow = false, this.onRest, required this.child});
  final Kind kind;
  final bool open;
  final EdgeInsets padding;
  final double? radius, height;

  /// The box's identity in the [Scene].
  final String? id;

  /// A grow bubble: its height animates when it opens or closes.
  final bool grow;

  /// Called whenever its body comes to rest.
  final VoidCallback? onRest;
  final Widget child;

  double get target => radius ?? (open ? bubble : square);

  @override
  State<Glass> createState() => GlassState();
}

class GlassState extends State<Glass> with TickerProviderStateMixin implements GlassBody {
  late final _sweep = AnimationController(vsync: this, value: 1);
  late final _morph = AnimationController(vsync: this, value: 1);
  Color? _old;
  late double _from = widget.target;
  Scene? _scene;
  GlassState? host;
  LayerScope? _layer;
  RenderSpace? Function()? _space;

  /// Its body, moved by the stage (boxes on a page and floats, not nested ones).
  final body = Mass();

  /// Hidden while a body with the same identity takes its place.
  bool hiddenForTwin = false;

  @override
  Kind get kind => widget.kind;
  @override
  String? get id => widget.id;
  @override
  bool get nested => host != null;
  bool get float => _layer?.float ?? false;
  bool get grow => widget.grow;
  PageLayer? get layer => _layer?.layer;
  Scene? get scene => _scene;
  @override
  double get radius => lerpDouble(_from, widget.target, Curves.ease.transform(_morph.value))!;

  /// The colour drawn now (the new one, once a sweep starts).
  Color get color => widget.kind.color;

  /// The render box the stage measures.
  RenderBox? get box {
    final r = context.findRenderObject();
    return r is RenderBox && r.attached && r.hasSize ? r : null;
  }

  /// Its space: the page's content it scrolls with, or the stage.
  RenderBox? get space {
    final s = _space?.call();
    return s != null && s.attached ? s : _scene?.stage;
  }

  @override
  Rect? get rect {
    final b = box;
    if (b == null) return null;
    final st = _scene?.stage;
    if (st != null && st.attached) return MatrixUtils.transformRect(b.getTransformTo(st), Offset.zero & b.size);
    return b.localToGlobal(Offset.zero) & b.size;
  }

  /// The box [c] is in: the outermost glass around it (the body that moves).
  static GlassState? hostOf(BuildContext c) {
    var h = c.getInheritedWidgetOfExactType<_InGlass>()?.host;
    while (h?.host != null) {
      h = h!.host;
    }
    return h;
  }

  /// A body the stage moves (on a page or floating; not inside another box).
  bool get moves => _scene != null && host == null;

  /// Hidden until the stage has placed it, and while its twin stands in.
  bool get hidden => moves && (!body.alive || hiddenForTwin);

  /// The light on its face, as the stage last computed it.
  final lit = ValueNotifier<List<Glow>>(const []);

  void setGlow(List<Glow> g) {
    if (!sameGlow(g, lit.value)) lit.value = g;
  }

  double? _drawnH;

  /// The height drawn for a laid-out [size]: a grow bubble whose new height
  /// the stage has not yet seen stays at the height it was drawn.
  double? drawnHeight(Size size) {
    if (!moves || !body.alive) return null;
    if (body.sz) return 2 * body.hh;
    if (grow && (size.height - 2 * body.lhh).abs() > .5) return 2 * body.hh;
    return null;
  }

  /// The stage moved it: repaint where it now stands, at its drawn height.
  void moved() {
    final h = body.sz ? 2 * body.hh : null;
    if (h != _drawnH) {
      _drawnH = h;
      if (mounted) setState(() {});
    }
    final r = context.findRenderObject();
    if (r is _RenderBody && r.attached) r.markNeedsPaint();
  }

  /// Where the stage draws it, relative to where it is laid out (null: there).
  Matrix4? transform(Size size) {
    if (!moves || !body.alive) return null;
    final b = body, sp = space, me = context.findRenderObject();
    if (sp == null || me is! RenderBox || !me.attached) return null;
    final at = MatrixUtils.transformPoint(me.getTransformTo(sp), Offset.zero);
    final dx = (b.x - b.hw) - at.dx, dy = (b.y - b.hh) - at.dy;
    if (dx.abs() < .01 && dy.abs() < .01 && b.a.abs() < 1e-4) return null;
    return Matrix4.translationValues(dx + size.width / 2, dy + size.height / 2, 0)
      ..rotateZ(b.a)
      ..translateByDouble(-size.width / 2, -size.height / 2, 0, 1);
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    host = context.getInheritedWidgetOfExactType<_InGlass>()?.host;
    _layer = LayerScope.of(context);
    _space = context.getInheritedWidgetOfExactType<_SpaceOf>()?.space;
    final s = SceneScope.of(context);
    if (s != _scene) {
      _scene?._remove(this);
      _scene = s?.._add(this);
    }
    body.key = widget.id;
  }

  @override
  void didUpdateWidget(Glass oldWidget) {
    super.didUpdateWidget(oldWidget);
    body.key = widget.id;
    final t = M.t(context);
    if (oldWidget.kind != widget.kind) {
      _old = oldWidget.kind.color;
      _sweep
        ..duration = t
        ..forward(from: 0);
    }
    if (oldWidget.target != widget.target) {
      _from = lerpDouble(_from, oldWidget.target, Curves.ease.transform(_morph.value))!;
      _morph
        ..duration = t
        ..forward(from: 0);
    }
    _scene?.changed();
  }

  @override
  void dispose() {
    _scene?._remove(this);
    _sweep.dispose();
    _morph.dispose();
    lit.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => _BodyBox(
        owner: this,
        child: AnimatedBuilder(
          animation: Listenable.merge([_sweep, _morph]),
          builder: (_, child) {
            final r = radius;
            return CustomPaint(
              painter: GlassPainter(widget.kind.color, _sweep.isAnimating ? _old : null, M.sweep.transform(_sweep.value), r, lit: lit, height: _drawnH, heightOf: drawnHeight),
              child: ClipPath(
                clipper: _GlassClip(r, _drawnH, drawnHeight),
                child: Padding(padding: widget.padding, child: child),
              ),
            );
          },
          child: _InGlass(host: this, child: widget.height == null ? widget.child : SizedBox(height: widget.height, child: widget.child)),
        ),
      );
}

/// The cushion a box is clipped to: its laid-out size, or its drawn height
/// while that animates.
class _GlassClip extends CustomClipper<Path> {
  const _GlassClip(this.r, this.h, this.heightOf);
  final double r;
  final double? h;
  final double? Function(Size) heightOf;
  @override
  Path getClip(Size size) => CushionGeometry.of(Size(size.width, heightOf(size) ?? h ?? size.height), r).path;
  @override
  bool shouldReclip(_GlassClip o) => o.r != r || o.h != h;
}

/// Places a body where the stage moves it, or hides it while it waits.
class _BodyBox extends SingleChildRenderObjectWidget {
  const _BodyBox({required this.owner, super.child});
  final GlassState owner;
  @override
  RenderObject createRenderObject(BuildContext context) => _RenderBody(owner);
  @override
  void updateRenderObject(BuildContext context, _RenderBody r) => r.glass = owner;
}

class _RenderBody extends RenderProxyBox {
  _RenderBody(this.glass);
  GlassState glass;

  @override
  void paint(PaintingContext context, Offset offset) {
    if (glass.hidden) return;
    final t = glass.transform(size);
    if (t == null) return super.paint(context, offset);
    context.pushTransform(needsCompositing, offset, t, super.paint);
  }

  @override
  bool hitTestChildren(BoxHitTestResult result, {required Offset position}) {
    final t = glass.transform(size);
    if (t == null) return super.hitTestChildren(result, position: position);
    return result.addWithPaintTransform(transform: t, position: position, hitTest: (r, p) => super.hitTestChildren(r, position: p));
  }

  @override
  void applyPaintTransform(RenderBox child, Matrix4 transform) {
    final t = glass.transform(size);
    if (t != null) transform.multiply(t);
  }
}

/// Paints a box: its colour in the cushion outline (at its drawn height),
/// the light through its walls over it, and the old colour being swept away.
class GlassPainter extends CustomPainter {
  GlassPainter(this.color, this.old, this.e, this.r, {this.lit, this.height, this.heightOf}) : super(repaint: lit);
  final Color color;
  final Color? old;
  final double e, r;

  /// The light on its face (repaints as it changes).
  final ValueListenable<List<Glow>>? lit;
  final double? height;
  final double? Function(Size)? heightOf;
  List<Glow> get glow => lit?.value ?? const [];

  @override
  void paint(Canvas canvas, Size size) {
    final s = Size(size.width, heightOf?.call(size) ?? height ?? size.height);
    final path = CushionGeometry.of(s, r).path;
    canvas.drawPath(path, Paint()..color = color);
    if (glow.isNotEmpty || (old != null && e < 1)) {
      canvas.save();
      canvas.clipPath(path);
      paintGlow(canvas, size, glow);
      if (old != null && e < 1) canvas.drawRect(Rect.fromLTRB(size.width * e, 0, size.width, s.height), Paint()..color = old!);
      canvas.restore();
    }
  }

  @override
  bool shouldRepaint(GlassPainter o) => o.color != color || o.old != old || o.e != e || o.r != r || o.lit != lit || o.height != height;
}

/// Provides a page's [Space] to the boxes in it.
class _SpaceOf extends InheritedWidget {
  const _SpaceOf({required this.space, required super.child});
  final RenderSpace? Function() space;
  @override
  bool updateShouldNotify(_SpaceOf old) => false;
}

/// A page's scrolling content as the boxes' space.
class SpaceOf extends StatefulWidget {
  const SpaceOf({super.key, required this.child});
  final Widget child;
  @override
  State<SpaceOf> createState() => _SpaceOfState();
}

class _SpaceOfState extends State<SpaceOf> {
  final _key = GlobalKey();
  @override
  Widget build(BuildContext context) => _SpaceOf(
        space: () => _key.currentContext?.findRenderObject() as RenderSpace?,
        child: Space(key: _key, child: widget.child),
      );
}
