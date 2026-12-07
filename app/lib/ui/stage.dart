// The stage under every screen (conventions: Light and material; Motion): the
// lit ground and the coloured, pixelated shadows the glass towers cast on it,
// the light on every box's face and every slab, and the bodies' motion: pages
// left are blown off by the wind, pages arrived at slide in like curling
// stones, a box on both pages glides, a new item launches from where it was
// made, grow bubbles grow and shrink with everything below reflowing, and a
// settled item is consumed into its door. The scene ticks as the Look says:
// every 30 s for the clock, every frame while the day cycles or anything
// moves. Port of docs/design/reference/app-logic.js layout, lists, frame,
// draw, shrinkBy and the shader in shaderFS (app/shaders/glass.frag).
import 'dart:async';
import 'dart:math';
import 'dart:ui' as ui;

import 'package:flutter/foundation.dart' show ValueListenable, listEquals;
import 'package:flutter/rendering.dart';
import 'package:flutter/scheduler.dart';
import 'package:material_ui/material_ui.dart';

import 'kit.dart';
import 'light.dart';
import 'motion.dart';
import 'shape.dart';

/// The most towers the shadow pass takes, nearest the screen first (the
/// reference's cap for its uniform budget).
const shadowTowers = 24;

/// Refractive index of crown glass at red, green and blue.
const _ior = [1.5143, 1.5168, 1.5224];

/// One frame of the shadow pass: the grid's top on the screen, its size in
/// shadow pixels, and the shader's uniforms in declaration order.
typedef ShadowFrame = ({double top, int w, int h, List<double> uniforms, int towers});

/// The shadow pass for [towers] (viewport centre, half sizes, angle, the
/// corner radius the outline reaches, kind) under [light] on a [view]-sized
/// screen, its pixel grid aligned to [gridY] (a scrolling page's origin, so
/// the pixels move with the page).
ShadowFrame shadowFrame(Light light, Size view, double gridY, List<({double x, double y, double hw, double hh, double a, double req, Kind kind})> towers) {
  final px = max(1, light.look.shadowPixel.round()).toDouble();
  final top = gridY - px * (gridY / px).ceil();
  final w = (view.width / px).ceil(), h = ((view.height - top) / px).ceil();
  final ch = h * px;
  // Nearest the screen first; ties keep their order.
  final ds = [
    for (final (i, t) in towers.indexed)
      () {
        final r = sqrt(t.hw * t.hw + t.hh * t.hh);
        final dx = max(0.0, (t.x - view.width / 2).abs() - view.width / 2 - r), dy = max(0.0, (t.y - top - ch / 2).abs() - ch / 2 - r);
        return (t, dx * dx + dy * dy, i);
      }(),
  ]..sort((a, b) => a.$2 != b.$2 ? a.$2.compareTo(b.$2) : a.$3.compareTo(b.$3));
  final n = min(ds.length, shadowTowers);
  final c = List.filled(4 * shadowTowers, 0.0), q = List.filled(4 * shadowTowers, 0.0), al = List.filled(4 * shadowTowers, 0.0);
  for (var i = 0; i < n; i++) {
    final t = ds[i].$1;
    c.setAll(4 * i, [t.x, t.y - top, t.hw, t.hh]);
    q.setAll(4 * i, [cos(t.a), sin(t.a), t.req, 0]);
    al.setAll(4 * i, [...absorption(t.kind, light.h), 0]);
  }
  final s = light.sun;
  return (
    top: top,
    w: w,
    h: h,
    towers: n,
    uniforms: [
      w.toDouble(), h.toDouble(), px, n.toDouble(),
      ...c, ...q, ...al,
      light.h,
      s.$1, s.$2 - top, s.$3,
      ...light.sc,
      ...light.sk,
      ..._ior,
      light.beta, light.lamp, light.opq, light.chroma,
    ],
  );
}

/// The shadow pass [f] drawn by [prog], one image pixel per shadow pixel.
ui.Image drawShadows(ui.FragmentProgram prog, ShadowFrame f) {
  final sh = prog.fragmentShader();
  for (var i = 0; i < f.uniforms.length; i++) {
    sh.setFloat(i, f.uniforms[i]);
  }
  final rec = ui.PictureRecorder();
  ui.Canvas(rec).drawRect(Rect.fromLTWH(0, 0, f.w.toDouble(), f.h.toDouble()), Paint()..shader = sh);
  final pic = rec.endRecording();
  final img = pic.toImageSync(f.w, f.h);
  pic.dispose();
  sh.dispose();
  return img;
}

/// The stage: provides the light and the scene to everything above it, draws
/// the ground and the shadows under it, and moves the bodies.
class Stage extends StatefulWidget {
  const Stage({super.key, required this.scene, required this.tuned, required this.child});
  final Scene scene;

  /// The look it is lit and moved by (the owner's tuned values).
  final Look tuned;
  final Widget child;

  /// The shadow shader. Loaded at start; until it is, the ground is drawn
  /// plain, as the reference draws it before its shader is ready. A shader that
  /// cannot load leaves it plain, and the failure goes to the log.
  static ui.FragmentProgram? program;
  static Future<void> load([String asset = 'shaders/glass.frag']) async {
    try {
      program ??= await ui.FragmentProgram.fromAsset(asset);
    } catch (e, s) {
      FlutterError.reportError(FlutterErrorDetails(exception: e, stack: s));
    }
  }

  @override
  State<Stage> createState() => StageState();
}

typedef _Nav = ({PageLayer from, PageLayer to, double dir});

class StageState extends State<Stage> with SingleTickerProviderStateMixin {
  late final Ticker _ticker = createTicker(_tick);
  late World world = World(Phys(widget.tuned));
  final _light = _LightNow();
  Size? _size;
  Timer? _clock;
  Duration _cycle = Duration.zero, _cycleAt = Duration.zero;
  final _repaint = ValueNotifier(0);

  ui.Image? _shadow;
  double _shadowTop = 0;
  List<double>? _uniforms;
  Light? _litBy;
  List<double>? _litKey;

  /// How many times the light through the walls was worked out, and the
  /// shadow pass drawn (each at most once a frame).
  int glowPasses = 0, shadowPasses = 0;

  PageLayer? _current;
  bool _started = false, _clearVT = false, _cont = false, _after = false;
  double? _last;
  final _deltas = <double>[];

  /// The direction and page of the last arrival, for its boxes still loading.
  _Nav? _arrived;
  final _painted = <GlassState, (double, double, double, double, bool)>{};

  Scene get scene => widget.scene;
  Light get light => _light.value;

  /// The light now: the reference's light() for the clock, or the day cycle's
  /// instant. Whatever is lit listens and repaints.
  void _relight() {
    final size = _size;
    if (size == null) return;
    _light.value = Light.at(DateTime.now(), widget.tuned, size, cycle: _cycle);
  }

  /// The shadow pass last drawn: its frame and its pixels.
  ShadowFrame? shadowFrameDrawn;
  ui.Image? get shadowImage => _shadow;

  static final _stages = <StageState>{};
  static bool _hooked = false;

  @override
  void initState() {
    super.initState();
    _stages.add(this);
    if (!_hooked) {
      _hooked = true;
      SchedulerBinding.instance.addPersistentFrameCallback((_) {
        for (final s in [..._stages]) {
          s._afterFrame();
        }
      });
    }
    _bind();
    // The light follows the clock: the reference redraws every 30 s.
    _clock = Timer.periodic(const Duration(seconds: 30), (_) {
      if (mounted) _relight();
    });
  }

  void _bind() {
    scene
      ..onChange = _poke
      ..shrinkBy = _shrinkBy;
  }

  @override
  void didUpdateWidget(Stage oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.scene != widget.scene) {
      oldWidget.scene.onChange = null;
      _bind();
    }
    // The day starts again at 05:00 when the cycle is turned on or off (the
    // reference resets its t0).
    if (oldWidget.tuned.cycleDay != widget.tuned.cycleDay) _cycle = Duration.zero;
    if (!identical(oldWidget.tuned, widget.tuned)) _relight();
  }

  @override
  void dispose() {
    _stages.remove(this);
    _clock?.cancel();
    _ticker.dispose();
    if (scene.onChange == _poke) scene.onChange = null;
    _shadow?.dispose();
    _repaint.dispose();
    _light.dispose();
    super.dispose();
  }

  /// Something in the scene changed: look at it after the next frame.
  void _poke() {
    if (!mounted) return;
    SchedulerBinding.instance.ensureVisualUpdate();
  }

  bool get _reduced => MediaQuery.maybeDisableAnimationsOf(context) ?? false;

  void _afterFrame() {
    if (!mounted || _after) return;
    _after = true;
    SchedulerBinding.instance.addPostFrameCallback((_) {
      _after = false;
      if (mounted) _layout();
    });
  }

  // --- Layout: what each body does after a frame -----------------------------------

  void _layout() {
    final st = scene.stage;
    if (st == null || !st.attached || !st.hasSize) return;
    final view = st.size;
    world
      ..vw = view.width
      ..vh = view.height
      ..p = Phys(widget.tuned);
    final reduced = _reduced;
    final shown = scene.layers.where((l) => l.shown).toList();
    final cur = shown.isEmpty ? null : shown.last;
    _Nav? nav;
    if (_started && cur != null && _current != null && cur != _current) {
      nav = (from: _current!, to: cur, dir: _dir(_current!, cur));
      _arrived = nav;
    }
    final glass = scene.glass.where((g) => g.moves).toList();
    final seen = <GlassState>[];
    final prev = <Mass, (double, double)>{};
    for (final g in glass) {
      final b = g.body, l = g.layer;
      final vis = l == null || l == cur || l.live.value || l == nav?.from || b.alive;
      final box = g.box, sp = g.space;
      if (!vis || box == null || sp == null || !sp.attached) {
        b
          ..alive = false
          ..mode = 0;
        continue;
      }
      final at = MatrixUtils.transformPoint(box.getTransformTo(sp), Offset.zero);
      final o = MatrixUtils.transformPoint(sp.getTransformTo(st), Offset.zero);
      prev[b] = (b.lhh, b.hh);
      b
        ..ox = o.dx
        ..oy = o.dy
        ..layer = l
        ..content = !g.float
        ..glass = g.float ? null : g.kind
        ..grow = g.grow
        ..measure(at.dx, at.dy, box.size.width, box.size.height);
      b.rad = min(g.radius, min(b.hw, b.hh));
      seen.add(g);
    }
    if (_clearVT || nav != null) {
      final pending = <void Function()>[];
      for (final g in glass) {
        g.body.vt = false;
        // Leaving the page finishes what was under way (a section closing, an
        // item being consumed) at once.
        if (nav != null && g.body.onRest != null) {
          pending.add(g.body.onRest!);
          g.body.onRest = null;
          g.body.onP?.call(1);
          g.body.onP = null;
        }
      }
      _clearVT = false;
      for (final f in pending) {
        f();
      }
    }
    final stones = <Mass>[], inserts = <Mass>[], winds = <Mass>[], reflows = <Mass>[];
    final newIn = <PageLayer?, List<GlassState>>{};
    final hadAlive = <PageLayer?>{for (final g in seen) if (g.body.alive && (g.layer == cur || g.layer == null)) g.layer};
    for (final g in seen) {
      final b = g.body, l = b.layer as PageLayer?;
      final inAct = l == null || l == cur;
      final had = b.alive;
      final moved = b.phx != null && sqrt((b.lx - b.phx!) * (b.lx - b.phx!) + (b.ly - b.phy!) * (b.ly - b.phy!)) > .5;
      if (!b.vt) {
        b
          ..hx0 = b.lx
          ..hy0 = b.ly;
      }
      b
        ..phx = b.lx
        ..phy = b.ly;
      if (inAct) {
        g.hiddenForTwin = false;
        if (had) {
          if (reduced) {
            if (b.mode != 0 || moved) world.rest(b);
            continue;
          }
          final (pl, ph) = prev[b]!;
          if (b.grow && !b.vt && (b.lhh - pl).abs() > .5 && (b.lhh - ph).abs() > .5) {
            final gh = 2 * (b.lhh - ph).abs();
            b
              ..sz = true
              ..sh0 = ph
              ..shf = b.lhh
              ..hh = ph;
            world.curlFrom(b, [b.x, b.y, 0], null, world.iceT(gh));
            reflows.add(b);
            continue;
          }
          if (!moved && nav == null && b.mode != 1) continue;
          final d = sqrt((b.x - b.hx0) * (b.x - b.hx0) + (b.y - b.hy0) * (b.y - b.hy0));
          if (d > .5 || b.a.abs() > 1e-3 || b.mode == 1) {
            world.curlFrom(b, null, null, world.iceT(d, b));
            reflows.add(b);
          } else if (b.mode == 0) {
            world.rest(b);
          }
        } else {
          b.alive = true;
          final twin = b.key == null ? null : scene.gone.remove(b.key);
          if (twin != null && twin.$1 == l && !reduced) {
            // The same item rebuilt (a queued message the server confirmed): it carries on.
            b
              ..x = twin.$2 - b.ox
              ..y = twin.$3 - b.oy
              ..a = twin.$4;
            final d = sqrt((b.x - b.hx0) * (b.x - b.hx0) + (b.y - b.hy0) * (b.y - b.hy0));
            d > .5 ? world.curlFrom(b, null, null, world.iceT(d, b)) : world.rest(b);
          } else {
            (newIn[l] ??= []).add(g);
          }
        }
      } else if (had) {
        if (reduced) {
          b
            ..alive = false
            ..mode = 0;
        } else if (b.mode != 1) {
          winds.add(b);
        }
      } else {
        b
          ..alive = false
          ..mode = 0;
      }
    }
    // New boxes: on a page just arrived at (or still loading after arriving)
    // they come in as its stones; on a page already standing they are new
    // items; on the first page shown, and with reduced motion, they are just there.
    for (final MapEntry(key: l, value: gs) in newIn.entries) {
      final arriving = l != null && !hadAlive.contains(l) && _arrived?.to == l;
      for (final g in gs) {
        final b = g.body;
        if (reduced || l == null || (!hadAlive.contains(l) && !arriving)) {
          world.rest(b);
        } else if (arriving) {
          stones.add(b);
        } else {
          inserts.add(b);
        }
      }
    }
    scene.gone.clear();
    if (nav != null && stones.isNotEmpty && winds.isNotEmpty) {
      final outBy = <String, Mass>{};
      final glassOf = {for (final g in seen) g.body: g};
      String sig(Mass b) => '${b.content}|${b.key ?? '${b.glass?.name ?? 'f'}|${(b.hw * 2).round()}|${(b.hh * 2).round()}|${_text(glassOf[b]!)}'}';
      for (final w in winds) {
        outBy.putIfAbsent(sig(w), () => w);
      }
      for (var i = stones.length - 1; i >= 0; i--) {
        final b = stones[i], k = sig(b), w = outBy[k];
        if (w == null) continue;
        outBy.remove(k);
        stones.removeAt(i);
        winds.remove(w);
        w
          ..alive = false
          ..mode = 0;
        glassOf[w]!.hiddenForTwin = true;
        final sx = w.x + w.ox - b.ox, sy = w.y + w.oy - b.oy;
        final d = sqrt((sx - b.hx0) * (sx - b.hx0) + (sy - b.hy0) * (sy - b.hy0));
        if (d > .5 || w.a.abs() > 1e-3) {
          world.curlFrom(b, [sx, sy, w.a], null, world.iceT(d, w));
        } else {
          world.rest(b);
        }
      }
    }
    final all = [for (final g in glass) g.body];
    if (stones.isNotEmpty) world.startStones(stones, _arrived?.dir ?? -1, all: all);
    if (inserts.isNotEmpty) {
      final lane = <Mass>[];
      for (final b in inserts) {
        final sp = b.key == null ? null : scene.spawn.remove(b.key);
        if (sp == null) {
          lane.add(b);
          continue;
        }
        final x = sp.$1 - b.ox, y = sp.$2 - b.oy;
        world.curlFrom(b, [x, y, sp.$3], null, world.iceT(sqrt((x - b.hx0) * (x - b.hx0) + (y - b.hy0) * (y - b.hy0))));
      }
      if (lane.isNotEmpty) {
        world.startStones(lane, -1, ice: true, all: all);
        final rc = [for (final r in reflows) if (r.content) r];
        if (rc.isNotEmpty) {
          for (final m in lane) {
            m
              ..mode = 3
              ..keep = true
              ..wait = rc
              ..wgrp = lane
              ..vx = 0
              ..vy = 0
              ..va = 0;
          }
        }
      }
    }
    if (winds.isNotEmpty) world.startWind(winds, nav?.dir ?? -1);
    _current = cur;
    _started = _started || cur != null;
    // Bodies resting with a callback waiting on it (a section that closed).
    for (final g in seen) {
      if (g.body.mode == 0 && !g.body.sz) g.widget.onRest?.call();
    }
    _live(glass, cur);
    _show(glass);
    if (World.moving(all)) {
      if (!_ticker.isActive) {
        _last = null;
        _cont = false;
        _ticker.start();
      }
    }
    _draw(still: !World.moving(all));
  }

  static String _text(GlassState g) {
    final out = StringBuffer();
    void visit(RenderObject r) {
      if (r is RenderParagraph) out.write(r.text.toPlainText());
      r.visitChildren(visit);
    }

    final r = g.context.findRenderObject();
    if (r != null) visit(r);
    return out.toString().replaceAll(RegExp(r'\s+'), ' ').trim();
  }

  /// The direction of travel between two pages: −1 moves content leftward.
  static double _dir(PageLayer from, PageLayer to) {
    final rf = from.rank, rt = to.rank;
    if (rf != null && rt != null) return rt >= rf ? -1 : 1;
    // A page outside the ranking: pushed on top it arrives leftward; popped,
    // what was under it comes back rightward.
    return from.onNavigator() ? -1 : 1;
  }

  /// A page out of view stays drawn while any of its boxes is still alive.
  void _live(List<GlassState> glass, PageLayer? cur) {
    final live = <PageLayer>{for (final g in glass) if (g.body.alive && g.layer != null && g.layer != cur) g.layer!};
    for (final l in scene.layers) {
      l.live.set(l != cur && live.contains(l));
    }
  }

  /// Repaints the bodies whose pose or drawn height changed.
  void _show(Iterable<GlassState> glass) {
    for (final g in glass) {
      final b = g.body;
      final k = (b.x + b.ox, b.y + b.oy, b.a, b.sz ? b.hh : -1.0, g.hidden);
      if (_painted[g] != k) {
        _painted[g] = k;
        g.moved();
      }
      if (b.sz && b.onP != null) b.onP!(((b.sh0 - b.hh) / max(1e-6, b.sh0 - b.shf)).clamp(0.0, 1.0));
    }
    _painted.removeWhere((g, _) => !g.mounted);
  }

  // --- Motion: the frame loop -----------------------------------------------------------

  void _tick(Duration elapsed) {
    final ts = elapsed.inMicroseconds / 1e6;
    var dt = _last == null ? 0.0 : ts - _last!;
    _last = ts;
    if (_cont && dt > 0) {
      _deltas.add(dt);
      if (_deltas.length > 30) _deltas.removeAt(0);
    }
    final per = _deltas.isEmpty ? 1 / 60 : _deltas.reduce(min);
    if (!_cont || dt <= 0) dt = per;
    dt = min(dt, 2 * per);
    final glass = [for (final g in scene.glass) if (g.moves) g];
    final all = [for (final g in glass) if (g.body.alive) g.body];
    final cycle = widget.tuned.cycleDay;
    final moving = World.moving(all);
    if (moving) {
      final gone = world.step(dt, all);
      if (gone.isNotEmpty) _live(glass, _current);
      _show(glass);
    }
    // The ticker restarts from zero; the day keeps its own count, of the
    // ticks the cycle was on for.
    final since = elapsed >= _cycleAt ? elapsed - _cycleAt : elapsed;
    _cycleAt = elapsed;
    if (cycle) {
      _cycle += since;
      _relight();
    }
    final still = !World.moving(all);
    _draw(still: still);
    _cont = !still || cycle;
    if (!_cont) _ticker.stop();
  }

  void _shrinkBy(GlassState host, double d, {void Function(double)? onP, required VoidCallback after}) {
    final b = host.body;
    if (!b.alive || _reduced) {
      onP?.call(1);
      after();
      return;
    }
    final collH = 2 * b.lhh - d, top = b.y - b.hh, dd = 2 * b.hh - collH;
    if (dd <= .5) {
      onP?.call(1);
      after();
      return;
    }
    final t = world.iceT(dd), bottom = b.ly + b.lhh;
    for (final g in scene.glass) {
      final o = g.body;
      if (o == b || !g.moves || !o.alive || o.layer != b.layer || o.content != b.content || o.mode == 1) continue;
      if (o.ly - o.lhh < bottom - .5) continue;
      o
        ..hy0 = o.ly - (2 * b.lhh - collH)
        ..vt = true;
      world.curlFrom(o, null, null, t);
    }
    b
      ..sz = true
      ..sh0 = b.hh
      ..shf = collH / 2
      ..hy0 = top + collH / 2
      ..vt = true;
    world.curlFrom(b, null, null, t);
    b
      ..onP = onP
      ..onRest = () {
        b.onP?.call(1);
        b.onP = null;
        _clearVT = true;
        after();
      };
    _show(scene.glass.where((g) => g.moves));
    if (!_ticker.isActive) {
      _last = null;
      _cont = false;
      _ticker.start();
    }
  }

  // --- Light: shadows, face light, slab light ----------------------------------------------

  void _draw({required bool still}) {
    final st = scene.stage;
    if (st == null || !st.attached || !st.hasSize || !_light.set) return;
    final view = st.size, l = light;
    final glass = [for (final g in scene.glass) if (g.mounted) g];
    // The towers of the page on view, where they stand at home.
    final els = <Tower>[];
    final elOf = <GlassState, int>{};
    for (final g in glass) {
      final b = g.body;
      if (!g.moves || !b.alive || b.glass == null || (g.layer != null && g.layer != _current)) continue;
      elOf[g] = els.length;
      els.add((r: [b.hx0 - b.hw + b.ox, b.hy0 - b.hh + b.oy, b.hx0 + b.hw + b.ox, b.hy0 + b.hh + b.oy], a: absorption(b.glass!, l.h)));
    }
    if (still) {
      final screen = Offset.zero & view;
      final faces = <(GlassState, Box4, int)>[], slabs = <(SlabBody, Box4)>[];
      for (final g in glass) {
        if (g.layer != null && g.layer != _current) continue;
        if (g.moves && !g.body.alive) continue;
        final r = g.rect;
        if (r == null || !r.overlaps(screen)) continue;
        var top = g;
        while (top.host != null) {
          top = top.host!;
        }
        faces.add((g, [r.left, r.top, r.right, r.bottom], elOf[top] ?? -1));
      }
      for (final s in [...scene.slabs]) {
        if (s.layer != null && s.layer != _current) continue;
        final r = s.rect;
        if (r == null || !r.overlaps(screen)) continue;
        slabs.add((s, [r.left, r.top, r.right, r.bottom]));
      }
      // The light through the walls is worked out again only when the light,
      // a tower or a lit box has moved since it last was (once a frame at most).
      final key = [
        for (final e in els) ...e.r,
        for (final (g, r, self) in faces) ...[identityHashCode(g).toDouble(), g.kind.index.toDouble(), self.toDouble(), ...r],
        for (final (s, r) in slabs) ...[identityHashCode(s).toDouble(), ...r],
      ];
      if (!identical(l, _litBy) || !listEquals(key, _litKey)) {
        _litBy = l;
        _litKey = key;
        glowPasses++;
        for (final (g, r, self) in faces) {
          g.setGlow(glow(l, r, enc01(g.color), absorption(g.kind, l.h), self, els));
        }
        for (final (s, r) in slabs) {
          s.glow = slabGlow(l, r, els);
        }
      }
    }
    // The shadow pass: every tower alive (a page leaving included).
    final prog = Stage.program;
    if (prog == null) return;
    final towers = shadowTowers();
    final page = _current == null ? null : glass.where((g) => g.layer == _current && g.moves && g.body.content).firstOrNull;
    final f = shadowFrame(l, view, page == null ? 0 : page.body.oy, towers);
    if (_uniforms != null && _same(_uniforms!, f.uniforms) && _shadowTop == f.top) return;
    _uniforms = f.uniforms;
    _shadowTop = f.top;
    shadowFrameDrawn = f;
    _shadow?.dispose();
    _shadow = drawShadows(prog, f);
    shadowPasses++;
    _repaint.value++;
  }

  /// The towers the shadow pass draws: every glass tower alive, where it
  /// stands now (a page leaving included; a box whose twin stands in, not).
  List<({double x, double y, double hw, double hh, double a, double req, Kind kind})> shadowTowers() => [
        for (final g in scene.glass)
          if (g.mounted && g.moves && g.body.alive && g.body.glass != null && !g.hiddenForTwin)
            (
              x: g.body.x + g.body.ox,
              y: g.body.y + g.body.oy,
              hw: g.body.hw,
              hh: g.body.hh,
              a: g.body.a,
              req: CushionGeometry.of(Size(2 * g.body.lhw, 2 * g.body.hh), g.body.rad).req,
              kind: g.body.glass!,
            ),
      ];

  static bool _same(List<double> a, List<double> b) {
    if (a.length != b.length) return false;
    for (var i = 0; i < a.length; i++) {
      if ((a[i] - b[i]).abs() > 1e-3) return false;
    }
    return true;
  }

  @override
  Widget build(BuildContext context) {
    final size = MediaQuery.sizeOf(context);
    if (!_light.set || size != _size) {
      _size = size;
      _relight();
      _uniforms = null;
    }
    if (widget.tuned.cycleDay && !_ticker.isActive) {
      _ticker.start();
    }
    return LightScope(
      light: _light,
      child: SceneScope(
        scene: scene,
        child: CustomPaint(
          painter: _Ground(this),
          child: _StageBox(scene: scene, child: widget.child),
        ),
      ),
    );
  }
}

/// The scene's light as it stands now, set by the stage once it knows its size.
class _LightNow extends ChangeNotifier implements ValueListenable<Light> {
  Light? _v;
  bool get set => _v != null;
  @override
  Light get value => _v!;
  set value(Light l) {
    _v = l;
    notifyListeners();
  }
}

/// The ground: the lit floor, and over it the shadow pass scaled up from its
/// pixels without smoothing.
class _Ground extends CustomPainter {
  _Ground(this.s) : super(repaint: Listenable.merge([s._repaint, s._light]));
  final StageState s;

  @override
  void paint(Canvas canvas, Size size) {
    canvas.drawRect(Offset.zero & size, Paint()..color = s.light.floor);
    final img = s._shadow;
    if (img == null) return;
    final px = max(1, s.light.look.shadowPixel.round()).toDouble();
    canvas.save();
    canvas.translate(0, s._shadowTop);
    canvas.scale(px);
    canvas.drawImage(img, Offset.zero, Paint()..filterQuality = FilterQuality.none);
    canvas.restore();
  }

  @override
  bool shouldRepaint(_Ground o) => o.s != s;
}

class _StageBox extends SingleChildRenderObjectWidget {
  const _StageBox({required this.scene, super.child});
  final Scene scene;
  @override
  RenderObject createRenderObject(BuildContext context) => _RenderStage(scene);
  @override
  void updateRenderObject(BuildContext context, _RenderStage r) => r.scene = scene;
}

class _RenderStage extends RenderProxyBox {
  _RenderStage(this._scene);
  Scene _scene;
  set scene(Scene s) {
    _scene = s;
    if (attached) s.stage = this;
  }

  @override
  void attach(PipelineOwner owner) {
    super.attach(owner);
    _scene.stage = this;
  }

  @override
  void detach() {
    if (_scene.stage == this) _scene.stage = null;
    super.detach();
  }
}

/// A page the stage shows: drawn while on view and while its boxes are still
/// being blown off after it leaves; only the page on view takes touches and
/// is read by screen readers. [float] marks what floats over the page (the
/// composer).
class SceneLayer extends StatefulWidget {
  const SceneLayer(this.name, {super.key, this.shown = true, this.float = false, required this.child});
  final String name;
  final bool shown, float;
  final Widget child;
  @override
  State<SceneLayer> createState() => _SceneLayerState();
}

class _SceneLayerState extends State<SceneLayer> {
  Scene? _scene;
  PageLayer? _layer;
  ModalRoute<Object?>? _route;

  bool get _on => widget.shown && (_route?.isCurrent ?? true);

  void _join() {
    final s = SceneScope.of(context);
    final r = ModalRoute.of(context);
    if (s != _scene || r != _route || _layer?.name != widget.name) {
      _leave();
      _scene = s;
      _route = r;
      _layer = s?.layer(r, widget.name)?..live.addListener(_rebuild);
      _layer?.onNavigator = () => r == null || r.isActive;
    }
    final l = _layer;
    if (l != null && l.shownBy[this] != _on) {
      // Leaving view, it stays drawn until the stage has looked at its boxes.
      if (l.shownBy[this] == true && !_on) l.live.hold = true;
      l.shownBy[this] = _on;
      _scene?.changed();
    }
  }

  void _leave() {
    final l = _layer;
    if (l == null) return;
    l.live.removeListener(_rebuild);
    l.shownBy.remove(this);
    _scene?.dropLayer(l);
    _layer = null;
  }

  void _rebuild() {
    if (mounted) setState(() {});
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _join();
  }

  @override
  void didUpdateWidget(SceneLayer old) {
    super.didUpdateWidget(old);
    _join();
  }

  @override
  void dispose() {
    _leave();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final on = _on, l = _layer;
    final drawn = on || (l?.live.value ?? false) || (l?.live.hold ?? false);
    Widget child = widget.child;
    if (l != null) child = LayerScope(layer: l, float: widget.float, child: child);
    if (M.reduced(context)) child = AnimatedOpacity(opacity: on ? 1 : 0, duration: M.fade, child: child);
    return Offstage(
      offstage: !drawn,
      child: TickerMode(
        enabled: drawn,
        child: IgnorePointer(ignoring: !on, child: ExcludeSemantics(excluding: !on, child: child)),
      ),
    );
  }
}
