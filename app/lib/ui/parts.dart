// The component grammar (conventions: Component grammar): slab circles,
// fields, toggles, grow bubbles, doors, key/value grids, badges, marks and
// dots, hatched graphics, page headers, messages, quotes and status items.
import 'dart:math';

import 'package:flutter/foundation.dart' show ValueListenable;
import 'package:flutter/rendering.dart';
import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../strings.dart';
import 'glyph.dart';
import 'kit.dart';
import 'light.dart';
import 'shape.dart';

// --- Slabs -------------------------------------------------------------------------

/// Paints the lit slab gradient inside [shape] (a circle or a cushion), and
/// over it the light through its walls.
class SlabPaint extends CustomPainter {
  SlabPaint(this.light, {this.radius, this.lit}) : super(repaint: Listenable.merge([light, lit]));

  /// The scene's light (repaints as it moves).
  final ValueListenable<Light> light;

  /// null: a true circle; else the cushion radius.
  final double? radius;
  final ValueListenable<List<Glow>>? lit;

  @override
  void paint(Canvas canvas, Size size) {
    final r = Offset.zero & size;
    final path = radius == null ? (Path()..addOval(r)) : CushionGeometry.of(size, radius!).path;
    canvas.drawPath(path, Paint()..shader = light.value.slab(r));
    final g = lit?.value ?? const [];
    if (g.isEmpty) return;
    canvas.save();
    canvas.clipPath(path);
    paintGlow(canvas, size, g);
    canvas.restore();
  }

  @override
  bool shouldRepaint(SlabPaint o) => o.light != light || o.radius != radius || o.lit != lit;
}

/// A slab in the scene: lit through its walls by the stage.
class Slab extends StatefulWidget {
  const Slab({super.key, this.radius, required this.child});

  /// null: a true circle; else the cushion radius.
  final double? radius;
  final Widget child;
  @override
  State<Slab> createState() => _SlabState();
}

class _SlabState extends State<Slab> implements SlabBody {
  final _lit = ValueNotifier<List<Glow>>(const []);
  @override
  ValueListenable<List<Glow>> get lit => _lit;
  Scene? _scene;
  PageLayer? _layer;

  @override
  PageLayer? get layer => _layer;

  @override
  Rect? get rect {
    final b = context.findRenderObject(), st = _scene?.stage;
    if (b is! RenderBox || !b.attached || !b.hasSize || st == null || !st.attached) return null;
    return MatrixUtils.transformRect(b.getTransformTo(st), Offset.zero & b.size);
  }

  @override
  set glow(List<Glow> g) {
    if (!sameGlow(g, _lit.value)) _lit.value = g;
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _layer = LayerScope.of(context)?.layer;
    final s = SceneScope.of(context);
    if (s != _scene) {
      _scene?.removeSlab(this);
      _scene = s?..addSlab(this);
    }
  }

  @override
  void dispose() {
    _scene?.removeSlab(this);
    _lit.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => CustomPaint(painter: SlabPaint(LightScope.of(context), radius: widget.radius, lit: _lit), child: widget.child);
}

/// A single action: a slab circle with its icon (36; the back button is 40).
/// Its label names the action and its object.
class Disc extends StatelessWidget {
  const Disc(this.glyph, {super.key, required this.label, required this.onTap, this.size = G.circle, this.turned = false, this.expanded, this.selected});
  final Glyph glyph;
  final String label;
  final VoidCallback onTap;
  final double size;
  final bool turned;
  final bool? expanded, selected;

  @override
  Widget build(BuildContext context) => Act(
        label: label,
        onTap: onTap,
        expanded: expanded,
        selected: selected,
        shape: const CircleBorder(),
        child: SizedBox.square(
          dimension: size,
          child: Slab(
            child: Center(
              child: AnimatedRotation(turns: turned ? .5 : 0, duration: M.ui(context, M.small), curve: Curves.ease, child: GlyphIcon(glyph)),
            ),
          ),
        ),
      );
}

/// Circles that pop in from the right edge when [shown]; they keep their room
/// either way, so nothing reflows.
class PopIn extends StatelessWidget {
  const PopIn({super.key, required this.shown, required this.children});
  final bool shown;
  final List<Widget> children;
  @override
  Widget build(BuildContext context) => ExcludeSemantics(
        excluding: !shown,
        child: IgnorePointer(
          ignoring: !shown,
          child: AnimatedOpacity(
            opacity: shown ? 1 : 0,
            duration: M.ui(context, M.popFade),
            child: AnimatedScale(
              scale: shown ? 1 : 0,
              alignment: Alignment.centerRight,
              duration: M.ui(context, M.pop),
              curve: Curves.ease,
              child: Row(mainAxisSize: MainAxisSize.min, spacing: G.rim, children: children),
            ),
          ),
        ),
      );
}

// --- Fields and toggles ----------------------------------------------------------------

/// A field: a vivid bubble a control row high, an input that fills what its
/// row leaves, a lowercase placeholder, and its own action as a circle at the
/// trailing end. The label is for screen readers only.
class Field extends StatelessWidget {
  const Field({
    super.key,
    required this.label,
    required this.placeholder,
    this.controller,
    this.focusNode,
    this.obscure = false,
    this.enabled = true,
    this.nested = false,
    this.lines = 1,
    this.actions = const [],
    this.onSubmitted,
    this.onChanged,
    this.capitalize = false,
    this.leading,
    this.id,
  });
  final String label, placeholder;
  final TextEditingController? controller;
  final FocusNode? focusNode;
  final bool obscure, enabled, nested, capitalize;
  final int? lines;
  final List<Widget> actions;
  final ValueChanged<String>? onSubmitted, onChanged;

  /// An icon before the input that names what the field does (find).
  final Glyph? leading;
  final String? id;

  @override
  Widget build(BuildContext context) => Glass(
        kind: Kind.vivid,
        open: true,
        id: id,
        padding: EdgeInsets.fromLTRB(nested ? G.inner : G.inset, G.rim, actions.isEmpty ? (nested ? G.inner : G.inset) : G.rim, G.rim),
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: G.circle),
          child: Row(spacing: G.rim, children: [
            if (leading != null) ExcludeSemantics(child: GlyphIcon(leading!, color: K.ink)),
            Expanded(
              child: Semantics(
                label: label,
                textField: true,
                child: TextField(
                  controller: controller,
                  focusNode: focusNode,
                  enabled: enabled,
                  obscureText: obscure,
                  autocorrect: !obscure,
                  enableSuggestions: !obscure,
                  minLines: 1,
                  maxLines: obscure ? 1 : lines,
                  textCapitalization: capitalize ? TextCapitalization.sentences : TextCapitalization.none,
                  style: T.text(),
                  cursorColor: K.ink,
                  onSubmitted: onSubmitted,
                  onChanged: onChanged,
                  decoration: InputDecoration.collapsed(hintText: placeholder, hintStyle: T.text(color: K.half)),
                ),
              ),
            ),
            ...actions,
          ]),
        ),
      );
}

/// A toggle: a green bubble showing the current state, with a swap circle.
class Toggle extends StatelessWidget {
  const Toggle({super.key, required this.state, required this.swapLabel, required this.onSwap, this.id});
  final String state, swapLabel;
  final VoidCallback onSwap;
  final String? id;
  @override
  Widget build(BuildContext context) => Glass(
        kind: Kind.green,
        open: true,
        id: id,
        padding: const EdgeInsets.fromLTRB(G.inset, G.rim, G.rim, G.rim),
        child: Row(mainAxisSize: MainAxisSize.min, spacing: G.inner, children: [
          Flexible(child: FittedBox(fit: BoxFit.scaleDown, child: Lab(state, trim: true))),
          Disc(Glyph.swap, label: swapLabel, onTap: onSwap),
        ]),
      );
}

// --- Containers ------------------------------------------------------------------------

/// A grow bubble: a green bubble with a header row inside the rim (title, any
/// badge, a chevron that turns when open); its contents expand in place.
class Grow extends StatefulWidget {
  const Grow({super.key, required this.title, required this.open, required this.onToggle, this.badge, this.header, this.id, this.textEnd = false, required this.children});
  final String title;
  final bool open;
  final VoidCallback onToggle;
  final Widget? badge;

  /// A custom header instead of the title (a tap's time and line).
  final Widget? header;
  final String? id;

  /// The contents end in text (a key/value grid), which sits 18 from the edge
  /// like the title, not on the rim like a box.
  final bool textEnd;
  final List<Widget> Function() children;

  @override
  State<Grow> createState() => _GrowState();
}

class _GrowState extends State<Grow> {
  /// Closing: the contents stay drawn, taking no room, while the bubble
  /// shrinks over them; they go once it comes to rest.
  bool _closing = false;

  @override
  void didUpdateWidget(Grow old) {
    super.didUpdateWidget(old);
    if (old.open && !widget.open) _closing = SceneScope.of(context) != null && !M.reduced(context);
    if (widget.open) _closing = false;
  }

  Widget _contents() => Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        const SizedBox(height: G.rim),
        Column(crossAxisAlignment: CrossAxisAlignment.stretch, spacing: G.rim, children: widget.children()),
        if (widget.textEnd) const SizedBox(height: G.inner),
      ]);

  @override
  Widget build(BuildContext context) {
    final w = widget;
    return Glass(
      kind: Kind.green,
      open: true,
      id: w.id,
      grow: true,
      onRest: _closing ? () => setState(() => _closing = false) : null,
      padding: const EdgeInsets.all(G.rim),
      child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        ConstrainedBox(
          constraints: const BoxConstraints(minHeight: G.circle),
          child: Row(spacing: G.inner, children: [
            const SizedBox(width: 0),
            Expanded(child: w.header ?? Lab(w.title, trim: true)),
            ?w.badge,
            Disc(Glyph.chevron, label: '${w.open ? S.close : S.open} ${w.title.toLowerCase()}', onTap: w.onToggle, turned: w.open, expanded: w.open),
          ]),
        ),
        if (w.open) _contents(),
        if (_closing) IgnorePointer(child: ExcludeSemantics(child: _Overhang(child: _contents()))),
      ]),
    );
  }
}

/// Lays its child out at full height but takes no room: what a closing grow
/// bubble still shows below its header while it shrinks.
class _Overhang extends SingleChildRenderObjectWidget {
  const _Overhang({super.child});
  @override
  RenderObject createRenderObject(BuildContext context) => _RenderOverhang();
}

class _RenderOverhang extends RenderProxyBox {
  @override
  void performLayout() {
    child?.layout(constraints.copyWith(minHeight: 0, maxHeight: double.infinity), parentUsesSize: false);
    size = constraints.constrain(Size(constraints.maxWidth, 0));
  }

  @override
  bool hitTestChildren(BoxHitTestResult result, {required Offset position}) => false;
}

/// A door: a clear bubble a control row high; behind it, a growing collection.
class Door extends StatelessWidget {
  const Door({super.key, required this.title, required this.count, required this.onTap, this.nested = false, this.id});
  final String title;
  final int count;
  final VoidCallback onTap;
  final bool nested;
  final String? id;
  @override
  Widget build(BuildContext context) => Act(
        label: count > 0 ? '$title $count' : title,
        onTap: onTap,
        shape: const Cushion(bubble),
        child: Glass(
          kind: Kind.clear,
          open: true,
          id: id,
          padding: EdgeInsets.symmetric(horizontal: nested ? G.inner : G.inset),
          child: ConstrainedBox(
            constraints: const BoxConstraints(minHeight: G.row),
            child: Row(children: [Expanded(child: Lab(title, trim: true)), if (count > 0) Lab('$count', trim: true)]),
          ),
        ),
      );
}

/// Keys at half black, values beside them.
class KV extends StatelessWidget {
  const KV(this.rows, {super.key, this.inset = G.inner});
  final List<(String, Widget)> rows;
  final double inset;
  @override
  Widget build(BuildContext context) => Padding(
        padding: EdgeInsets.symmetric(horizontal: inset),
        child: Table(
          columnWidths: const {0: IntrinsicColumnWidth(), 1: FlexColumnWidth()},
          defaultVerticalAlignment: TableCellVerticalAlignment.middle,
          children: [
            for (final (i, (k, v)) in rows.indexed)
              TableRow(children: [
                Padding(padding: EdgeInsets.only(right: G.kvCol, top: i == 0 ? 0 : G.kvRow), child: Lab(k, color: K.half)),
                Padding(padding: EdgeInsets.only(top: i == 0 ? 0 : G.kvRow), child: v),
              ]),
          ],
        ),
      );
}

/// A LAB value with an optional STAMP after it.
class Val extends StatelessWidget {
  const Val(this.text, {super.key, this.stamp});
  final String text;
  final String? stamp;
  @override
  Widget build(BuildContext context) => Wrap(spacing: G.rim, crossAxisAlignment: WrapCrossAlignment.center, children: [
        Lab(text),
        if (stamp != null && stamp!.isNotEmpty) Stamp(stamp!),
      ]);
}

/// A page header: a clear square, the TITLE left, a label or stamp right,
/// anything else below.
class PageHead extends StatelessWidget {
  const PageHead({super.key, required this.title, this.trailing, this.below = const [], this.id});
  final String title;
  final Widget? trailing;
  final List<Widget> below;
  final String? id;
  @override
  Widget build(BuildContext context) => Glass(
        kind: Kind.clear,
        id: id,
        padding: const EdgeInsets.symmetric(horizontal: G.squareH, vertical: G.squareV),
        child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          Wrap(alignment: WrapAlignment.spaceBetween, crossAxisAlignment: WrapCrossAlignment.center, spacing: G.squareV, children: [Heading(title), ?trailing]),
          for (final b in below) Padding(padding: const EdgeInsets.only(top: G.inner), child: b),
        ]),
      );
}

// --- Marks, dots, badges, graphics -------------------------------------------------------

/// A recorded moment (a tap): a 6 × 6 vivid square.
class Mark extends StatelessWidget {
  const Mark({super.key});
  @override
  Widget build(BuildContext context) => Semantics(
        container: true,
        label: S.tapped,
        child: const SizedBox.square(dimension: G.mark, child: ColoredBox(color: K.vivid)),
      );
}

/// A live state: a 6 px round dot.
class Dot extends StatelessWidget {
  const Dot(this.color, {super.key, this.label});
  final Color color;
  final String? label;
  @override
  Widget build(BuildContext context) => Semantics(
        label: label,
        child: Container(width: G.dot, height: G.dot, decoration: BoxDecoration(color: color, shape: BoxShape.circle)),
      );
}

/// A count that calls attention: vivid, 13 high; nothing at zero.
class CountBadge extends StatelessWidget {
  const CountBadge(this.n, {super.key});
  final int n;
  @override
  Widget build(BuildContext context) {
    if (n <= 0) return const SizedBox.shrink();
    const figure = 0.8203 * 9; // one figure of LAB, 0.8203 em
    return Container(
      height: G.badge,
      constraints: const BoxConstraints(minWidth: G.badge),
      padding: const EdgeInsets.symmetric(horizontal: (G.badge - figure) / 2),
      color: K.vivid,
      alignment: Alignment.center,
      child: Text('$n', style: T.trimmed(T.lab()).copyWith(letterSpacing: 0)),
    );
  }
}

/// Black hatched bars: each bar 2 px ink with 1 px gaps across it. [levels]
/// are 0..1 heights of vertical bars (waveforms, the day by the hour).
class Hatch extends StatelessWidget {
  const Hatch(this.levels, {super.key, this.height = G.circle, this.at});
  final List<double> levels;
  final double height;

  /// Played share 0..1 while the owner plays it: a vivid playhead there.
  final double? at;
  @override
  Widget build(BuildContext context) =>
      SizedBox(height: height, width: double.infinity, child: CustomPaint(painter: _HatchPainter(levels, at)));
}

class _HatchPainter extends CustomPainter {
  _HatchPainter(this.levels, this.at);
  final List<double> levels;
  final double? at;
  // The reference's bars take 55% of their slot.
  static const _fill = .55;
  @override
  void paint(Canvas canvas, Size s) {
    if (levels.isEmpty) return;
    final slot = s.width / levels.length;
    for (var i = 0; i < levels.length; i++) {
      if (levels[i] <= 0) continue; // nothing heard: no bar
      final h = max(2.0, (levels[i].clamp(0, 1) * s.height / 3).round() * 3.0);
      final top = (s.height - h) / 2;
      final ink = Paint()..color = K.ink;
      for (var y = top; y < top + h - .5; y += 3) {
        canvas.drawRect(Rect.fromLTWH(i * slot, y, slot * _fill, 2), ink);
      }
    }
    if (at != null) canvas.drawRect(Rect.fromLTWH(at!.clamp(0, 1) * s.width, 0, 2, s.height), Paint()..color = K.vivid);
  }

  @override
  bool shouldRepaint(_HatchPainter o) => o.levels != levels || o.at != at;
}

/// A level (battery): a horizontal bar of vertical 2 px ink lines, 1 px apart.
class Level extends StatelessWidget {
  const Level(this.share, {super.key, required this.label});
  final double share;
  final String label;
  @override
  Widget build(BuildContext context) => Semantics(
        label: label,
        child: SizedBox(height: 9, width: double.infinity, child: CustomPaint(painter: _LevelPainter(share))),
      );
}

class _LevelPainter extends CustomPainter {
  _LevelPainter(this.share);
  final double share;
  @override
  void paint(Canvas canvas, Size s) {
    final p = Paint()..color = K.ink;
    for (var x = 0.0; x < s.width * share.clamp(0, 1) - .5; x += 3) {
      canvas.drawRect(Rect.fromLTWH(x, 0, 2, s.height), p);
    }
  }

  @override
  bool shouldRepaint(_LevelPainter o) => o.share != share;
}

/// The day by the hour from the cut: talk as hatched bars, taps as marks at
/// their minute above them. A control row's circle high: marks, rim, bars.
class Ribbon extends StatelessWidget {
  const Ribbon({super.key, required this.ribbon, required this.cut});
  final Json? ribbon;
  final DateTime? cut;
  @override
  Widget build(BuildContext context) {
    final hours = List<double>.filled(24, 0);
    final start = cut?.hour ?? 4;
    for (final h in (ribbon?['hours'] as List? ?? const [])) {
      final hour = (h as Json)['hour'] as int;
      hours[(hour - start) % 24] = ((h['seconds'] as num) / 3600).clamp(0, 1).toDouble();
    }
    final taps = [
      for (final t in (ribbon?['taps'] as List? ?? const []))
        if (when(t) != null && cut != null) (when(t)!.difference(cut!).inSeconds / 86400).clamp(0, 1).toDouble(),
    ];
    return Semantics(
      label: '${S.taps} ${taps.length}',
      child: SizedBox(
        height: G.circle,
        child: LayoutBuilder(builder: (context, box) {
          final w = box.maxWidth;
          return Stack(children: [
            for (final x in taps) Positioned(left: x * w - G.mark / 2, top: 0, child: const Mark()),
            Positioned(
              left: 0,
              right: 0,
              bottom: 0,
              height: G.circle - G.mark - G.rim,
              child: ExcludeSemantics(child: Hatch(hours, height: G.circle - G.mark - G.rim)),
            ),
          ]);
        }),
      ),
    );
  }
}

// --- Messages, quotes and status items ------------------------------------------------------

/// A quote: an inner box in its source's colour; who and when, then the words.
class QuoteBox extends StatelessWidget {
  const QuoteBox({super.key, required this.who, required this.when, required this.text, required this.kind, this.clamp, this.open = false, this.trailing});
  final String who, when, text;
  final Kind kind;
  final int? clamp;
  final bool open;
  final Widget? trailing;
  @override
  Widget build(BuildContext context) => Glass(
        kind: kind,
        open: open,
        padding: open ? const EdgeInsets.fromLTRB(G.inner, G.rim, G.rim, G.rim) : const EdgeInsets.symmetric(horizontal: G.squareH, vertical: G.rim),
        child: Row(spacing: G.inner, children: [
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
              Wrap(spacing: G.rim, crossAxisAlignment: WrapCrossAlignment.center, children: [if (who.isNotEmpty) Lab(who), if (when.isNotEmpty) Stamp(when)]),
              Body(text, maxLines: clamp),
            ]),
          ),
          ?trailing,
        ]),
      );
}

/// A message: a square in its source's colour, TEXT then a STAMP. Plebian's
/// sit left (at most 86% wide), yours right (at most 80%).
class Message extends StatelessWidget {
  const Message({super.key, required this.mine, required this.text, required this.stamp, this.quote, this.label, this.onTap, this.onLongPress, this.id});
  final bool mine;
  final String text, stamp;
  final Widget? quote;
  final String? label, id;
  final VoidCallback? onTap, onLongPress;
  @override
  Widget build(BuildContext context) {
    final box = Glass(
      kind: mine ? Kind.orange : Kind.clear,
      id: id,
      padding: const EdgeInsets.symmetric(horizontal: G.squareH, vertical: G.squareV),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
        if (quote != null) Padding(padding: const EdgeInsets.only(bottom: G.rim), child: quote),
        Body(text),
        if (stamp.isNotEmpty) Padding(padding: const EdgeInsets.only(top: G.line), child: Stamp(stamp)),
      ]),
    );
    return LayoutBuilder(
      builder: (context, c) => Align(
        alignment: mine ? Alignment.centerRight : Alignment.centerLeft,
        child: ConstrainedBox(
          constraints: BoxConstraints(maxWidth: c.maxWidth * (mine ? G.owner : G.agent)),
          child: onTap == null ? box : Act(label: label ?? text, onTap: onTap!, onLongPress: onLongPress, shape: const Cushion(square), child: box),
        ),
      ),
    );
  }
}

/// A status item (task, proposal, draft, claim, cart): a box in its status
/// colour, a bubble while open and a square once settled. Tag and status on
/// top, then TEXT, then metadata; its actions as circles on the right, with
/// their room kept. Three layouts, as the reference draws them:
/// - beside: the circle beside the words (tasks, claims, questions);
/// - panel: circles that wait for the item to be selected (proposals, the
///   archive): the top row spans the box and the circles pop in beside the
///   words;
/// - card: a card with a source (a cart): the stamp row is also its action row.
class StatusItem extends StatefulWidget {
  const StatusItem({
    super.key,
    required this.kind,
    required this.open,
    required this.tag,
    this.status,
    this.time,
    required this.text,
    this.meta,
    this.source,
    this.actions = const [],
    this.selectable,
    this.nested = false,
    this.width,
    this.onTap,
    this.onLongPress,
    this.id,
  });
  final Kind kind;
  final bool open;
  final String tag, text;
  final String? status, time, meta, source, id;
  final List<Widget> actions;

  /// The circles pop in once the item is selected; by default, with more than
  /// one decision.
  final bool? selectable;

  /// Inside a section's rim: the words sit 12 in, level with its title.
  final bool nested;
  final double? width;

  /// Tapping the words (discuss), when the item is not selectable.
  final VoidCallback? onTap;
  final VoidCallback? onLongPress;
  @override
  State<StatusItem> createState() => _StatusItemState();
}

class _StatusItemState extends State<StatusItem> {
  bool _sel = false;

  @override
  Widget build(BuildContext context) {
    final w = widget;
    final pick = w.actions.isNotEmpty && (w.selectable ?? w.actions.length > 1);
    final right = w.status != null ? Lab(w.status!) : (w.time != null ? Stamp(w.time!) : null);
    final left = w.nested ? G.inner : (w.open ? G.inset : G.squareH);
    final vInset = w.open ? G.inner : G.squareV;
    final circles = w.actions.isEmpty
        ? null
        : pick
            ? PopIn(shown: _sel, children: w.actions)
            : Row(mainAxisSize: MainAxisSize.min, spacing: G.rim, children: w.actions);
    final top = SizedBox(
      width: double.infinity,
      child: Wrap(alignment: WrapAlignment.spaceBetween, crossAxisAlignment: WrapCrossAlignment.center, spacing: G.squareV, children: [Lab(w.tag), ?right]),
    );
    final words = Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
      Body(w.text),
      if (w.meta != null && w.meta!.isNotEmpty) Padding(padding: const EdgeInsets.only(top: G.line), child: Lab(w.meta!)),
    ]);
    final tap = pick ? () => setState(() => _sel = !_sel) : w.onTap;
    Widget act(Widget child) => tap == null
        ? child
        : Act(
            label: '${w.tag}${S.dot}${w.text}',
            onTap: tap,
            onLongPress: w.onLongPress,
            expanded: pick ? _sel : null,
            shape: const RoundedRectangleBorder(),
            child: SizedBox(width: double.infinity, child: child),
          );
    final room = circles == null ? null : SizedBox(width: G.reserve(w.actions.length), child: Align(alignment: Alignment.centerRight, child: circles));
    final Widget inner;
    if (w.source != null) {
      inner = Column(crossAxisAlignment: CrossAxisAlignment.stretch, mainAxisSize: MainAxisSize.min, children: [
        Padding(
          padding: EdgeInsets.only(right: left - G.rim, top: vInset - G.rim),
          child: act(Column(crossAxisAlignment: CrossAxisAlignment.start, children: [top, Padding(padding: const EdgeInsets.only(top: G.line), child: words)])),
        ),
        ConstrainedBox(
          constraints: const BoxConstraints(minHeight: G.circle),
          child: Row(spacing: G.squareV, children: [Expanded(child: Stamp(w.source!)), ?circles]),
        ),
      ]);
    } else if (pick) {
      inner = act(Padding(
        padding: EdgeInsets.symmetric(vertical: vInset - G.rim),
        child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, mainAxisSize: MainAxisSize.min, children: [
          Padding(padding: const EdgeInsets.only(right: G.rim), child: top),
          ConstrainedBox(
            constraints: const BoxConstraints(minHeight: G.circle),
            child: Row(spacing: G.inner, children: [Expanded(child: words), ?room]),
          ),
        ]),
      ));
    } else {
      inner = Row(spacing: G.inner, children: [
        Expanded(
          child: Padding(
            padding: EdgeInsets.symmetric(vertical: vInset - G.rim),
            child: act(Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
              top,
              Padding(padding: const EdgeInsets.only(top: G.line), child: words),
            ])),
          ),
        ),
        ?room,
      ]);
    }
    final box = Glass(
      kind: w.kind,
      open: w.open,
      id: w.id,
      padding: EdgeInsets.fromLTRB(left, G.rim, w.actions.isEmpty ? left : G.rim, G.rim),
      child: inner,
    );
    return w.width == null
        ? box
        : LayoutBuilder(builder: (_, c) => Align(alignment: Alignment.centerLeft, child: SizedBox(width: c.maxWidth * w.width!, child: box)));
  }
}
