// What every page shares: loading a projection, the page's scroll with the
// page padding, the nav pill and back, pushed pages, and the items several
// pages draw: thread events, claims, heard lines and day rows.
import 'dart:math';

import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../model.dart';
import '../strings.dart';
import 'glyph.dart';
import 'journal.dart';
import 'kit.dart';
import 'light.dart';
import 'parts.dart';
import 'shape.dart';

/// Loads [path] and rebuilds with what the server returns; refetches whenever
/// something lands on the event stream.
class Loaded extends StatefulWidget {
  const Loaded(this.path, {super.key, this.query, required this.builder});
  final String path;
  final Map<String, String>? query;
  final Widget Function(BuildContext, Json) builder;
  @override
  State<Loaded> createState() => _LoadedState();
}

class _LoadedState extends State<Loaded> {
  Json? _data;
  bool _failed = false;
  int _rev = -1;
  int _asked = 0;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final m = AppModel.of(context);
    // A page the owner is not looking at waits to refetch until it is shown.
    if (m.revision != _rev && (Shown.of(context) || _data == null)) {
      _rev = m.revision;
      _fetch(m);
    }
  }

  @override
  void didUpdateWidget(Loaded old) {
    super.didUpdateWidget(old);
    if (old.path != widget.path || old.query?.toString() != widget.query?.toString()) {
      _data = null; // another projection: never build it from the last one's data
      _fetch(AppModel.of(context));
    }
  }

  Future<void> _fetch(AppModel m) async {
    final n = ++_asked;
    try {
      final d = await m.api.get(widget.path, widget.query) as Json;
      if (mounted && n == _asked) {
        setState(() {
          _data = d;
          _failed = false;
        });
      }
    } catch (_) {
      if (mounted && n == _asked) setState(() => _failed = true);
    }
  }

  @override
  Widget build(BuildContext context) {
    final d = _data;
    if (d != null) return widget.builder(context, d);
    return _failed ? Lab(S.unreachable, color: K.half) : const SizedBox.shrink();
  }
}

/// Whether the page below is the one on view (the root's pages stay built
/// behind the one shown).
class Shown extends InheritedWidget {
  const Shown({super.key, required this.on, required super.child});
  final bool on;
  static bool of(BuildContext c) => c.dependOnInheritedWidgetOfExactType<Shown>()?.on ?? true;
  @override
  bool updateShouldNotify(Shown old) => old.on != on;
}

/// A page's content: a column of boxes on the lit ground, with the page
/// padding (68 on top, clear of the nav) and the density's gap between boxes.
class Pane extends StatelessWidget {
  const Pane({super.key, required this.children, this.reverse = false, this.bottom = G.bottom, this.controller});
  final List<Widget> children;
  final bool reverse;
  final double bottom;
  final ScrollController? controller;
  @override
  Widget build(BuildContext context) {
    final pad = MediaQuery.paddingOf(context);
    final edge = EdgeInsets.fromLTRB(G.margin, G.top + pad.top, G.margin, bottom + pad.bottom);
    final column = Column(crossAxisAlignment: CrossAxisAlignment.stretch, spacing: look.gap, children: children);
    // A reversed pane (chat) stacks from the bottom, like the thread it is.
    return LayoutBuilder(
      builder: (context, box) => SingleChildScrollView(
        controller: controller,
        reverse: reverse,
        padding: edge,
        child: reverse
            ? ConstrainedBox(
                constraints: BoxConstraints(minHeight: max(0, box.maxHeight - edge.vertical)),
                child: Column(mainAxisAlignment: MainAxisAlignment.end, crossAxisAlignment: CrossAxisAlignment.stretch, children: [column]),
              )
            : column,
      ),
    );
  }
}

/// A pushed page: its pane, any floats, the nav pill and back.
class Frame extends StatelessWidget {
  const Frame({super.key, required this.child, this.floats = const []});
  final Widget child;
  final List<Widget> floats;
  @override
  Widget build(BuildContext context) => Scaffold(
        backgroundColor: LightScope.of(context).floor,
        body: Stack(children: [Positioned.fill(child: child), ...floats, const Chrome()]),
      );
}

/// The nav pill at the top left and, on pushed pages, back at the top right.
class Chrome extends StatelessWidget {
  const Chrome({super.key});
  @override
  Widget build(BuildContext context) {
    final pad = MediaQuery.paddingOf(context);
    final m = AppModel.maybeOf(context);
    final nav = Navigator.maybeOf(context);
    final pushed = nav != null && (ModalRoute.of(context)?.canPop ?? false);
    final hide = m?.navOpen ?? false;
    return Positioned(
      top: pad.top + G.margin,
      left: G.margin,
      right: G.margin,
      child: Stack(alignment: Alignment.centerRight, children: [
        const Align(alignment: Alignment.centerLeft, child: NavPill()),
        if (pushed)
          AnimatedSlide(
            offset: Offset(hide ? (G.back + G.margin) / G.back : 0, 0),
            duration: M.ui(context, M.small),
            curve: Curves.ease,
            child: ExcludeSemantics(
              excluding: hide,
              child: Disc(Glyph.back, size: G.back, label: S.back, onTap: () => nav.maybePop()),
            ),
          ),
      ]),
    );
  }
}

/// The nav: a slab pill, 40 high. Collapsed it is the wordmark and the hand;
/// open it holds CHAT · JOURNAL · TASKS · OMI · gear across the width, with
/// status dots after their labels (vivid: open tasks; live: the Omi connected).
class NavPill extends StatelessWidget {
  const NavPill({super.key});

  static const pages = [S.chat, S.journal, S.tasks, S.omi, S.settings];

  @override
  Widget build(BuildContext context) {
    final m = AppModel.maybeOf(context);
    final open = m?.navOpen ?? false;
    final light = LightScope.of(context);
    final scale = MediaQuery.textScalerOf(context);
    final wm = TextPainter(text: TextSpan(text: S.wordmark, style: T.wordmark()), textScaler: scale, textDirection: TextDirection.ltr)..layout();
    final collapsed = G.margin + wm.width + G.rim + Manicule.size.width + G.margin;
    final head = Row(mainAxisSize: MainAxisSize.min, spacing: G.rim, children: [
      Text(S.wordmark, style: T.wordmark()),
      TweenAnimationBuilder<double>(
        tween: Tween(end: open ? 1 : 0),
        duration: M.ui(context, M.small),
        curve: Curves.ease,
        builder: (_, f, _) => Manicule(flip: f),
      ),
    ]);
    return LayoutBuilder(builder: (context, box) {
      final full = box.maxWidth;
      return AnimatedContainer(
        duration: M.ui(context, M.small),
        curve: Curves.ease,
        width: open ? full : collapsed,
        constraints: const BoxConstraints(minHeight: G.nav),
        child: CustomPaint(
          painter: SlabPaint(light, radius: bubble),
          child: ClipPath(
            clipper: const ShapeBorderClipper(shape: Cushion(bubble)),
            child: UnconstrainedBox(
              constrainedAxis: Axis.vertical,
              alignment: Alignment.centerLeft,
              clipBehavior: Clip.hardEdge,
              child: SizedBox(
              width: open ? full : collapsed,
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: G.margin),
                child: Row(mainAxisAlignment: MainAxisAlignment.spaceBetween, children: [
                  if (m == null) Padding(padding: const EdgeInsets.symmetric(vertical: G.margin), child: head)
                  else
                    Act(label: S.menu, expanded: open, onTap: m.toggleNav, shape: const RoundedRectangleBorder(),
                        child: ConstrainedBox(constraints: const BoxConstraints(minHeight: G.nav), child: Center(child: head))),
                  if (open && m != null) ...[
                    // Spaced evenly; at a raised font size each label scales down to fit.
                    Expanded(
                      child: Padding(
                        padding: const EdgeInsets.only(left: G.margin),
                        child: Row(mainAxisAlignment: MainAxisAlignment.spaceBetween, children: [
                          for (final (i, name) in pages.indexed) Flexible(child: FittedBox(fit: BoxFit.scaleDown, child: _NavItem(i, name))),
                        ]),
                      ),
                    ),
                  ],
                ]),
              ),
              ),
            ),
          ),
        ),
      );
    });
  }
}

class _NavItem extends StatelessWidget {
  const _NavItem(this.i, this.name);
  final int i;
  final String name;
  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    final on = m.tab == i; // a pushed page belongs to the page it was opened from
    final color = on ? K.white : K.dim;
    void go() {
      Navigator.of(context).popUntil((r) => r.isFirst);
      m.setTab(i);
    }

    final Widget label = i == 4 ? GlyphIcon(Glyph.gear, color: color) : Lab(name, color: color, trim: true);
    Widget item(bool lit, {Color? dot, String? state}) => Act(
          label: [name, ?state].join(S.dot),
          selected: on,
          onTap: go,
          shape: const RoundedRectangleBorder(),
          child: ConstrainedBox(
            constraints: const BoxConstraints(minHeight: G.nav),
            child: Row(mainAxisSize: MainAxisSize.min, spacing: G.rim, children: [label, if (lit) Dot(dot!)]),
          ),
        );
    if (i == 2) {
      return Loaded('/v1/open', builder: (c, o) {
        final n = (o['questions'] as List? ?? const []).length + (o['drafts'] as List? ?? const []).length;
        return item(n > 0, dot: K.vivid, state: n > 0 ? S.openTasks : null);
      });
    }
    final live = i == 3 && const {'live', 'syncing'}.contains(m.omiState?['state']);
    return item(live, dot: K.live, state: live ? S.live : null);
  }
}

/// Push a page; the nav closes while it is up and comes back as it was.
Future<R?> push<R>(BuildContext context, Widget w) {
  final m = AppModel.maybeOf(context);
  final was = m?.navOpen ?? false;
  if (was) m!.toggleNav();
  return Navigator.of(context).push<R>(page(w)).whenComplete(() {
    if (was && !m!.navOpen) m.toggleNav();
  });
}

/// Discuss an item: chat opens with it quoted in its own colour.
void quoteAndGo(BuildContext context, String kind, String id, String text, {String who = '', String when = '', Kind tone = Kind.clear}) {
  AppModel.of(context).quoteItem(kind, id, text, who: who, when: when, tone: tone.name);
  Navigator.of(context).popUntil((r) => r.isFirst);
}

Kind toneOf(String name) => Kind.values.firstWhere((k) => k.name == name, orElse: () => Kind.clear);

/// One event of the thread: a message, a draft, a question or a step.
class EventItem extends StatelessWidget {
  const EventItem(this.e, {super.key, this.onBrowser});
  final Json e;
  final VoidCallback? onBrowser;

  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    final id = e['id'] as String;
    final at = stamp(e['at']);
    void tap() => m.makeTap(e['at'] as String, {'kind': 'event', 'id': id});
    switch (e['type']) {
      case 'message':
        final text = e['text'] as String? ?? '';
        final mine = e['from'] == 'owner';
        return Message(
          mine: mine,
          text: text,
          stamp: at,
          onTap: () => quoteAndGo(context, 'line', id, text, who: mine ? S.you : S.plebian, when: at, tone: mine ? Kind.orange : Kind.clear),
          onLongPress: tap,
        );
      case 'draft':
        final rec = e['record'] as Json? ?? const {};
        final shown = e['shown'] as String? ?? '';
        final step = '${e['step'] ?? ''}';
        final (kind, open, word) = switch (e['state']) {
          'ran' => (Kind.green, false, S.placed),
          'declined' => (Kind.red, false, S.dropped),
          'failed' => (Kind.red, false, S.failed),
          _ => (Kind.yellow, true, S.pending),
        };
        final who = '${S.draft}${S.dot}$step';
        void discuss() => quoteAndGo(context, 'draft', '${e['draft_id']}', shown, who: who, when: at, tone: kind);
        return StatusItem(
          kind: kind,
          open: open,
          width: G.agent,
          tag: who,
          status: word,
          text: shown,
          meta: [
            for (final (k, w) in const [('as_drafted', S.asDrafted), ('changed', S.changed), ('turned_down', S.turnedDown)])
              if ((rec[k] ?? 0) != 0) '${rec[k]} $w',
          ].join(S.dot),
          onTap: discuss,
          onLongPress: tap,
          actions: [Disc(Glyph.reply, label: '${S.discuss}: ${shown.split('\n').first}', onTap: discuss)],
        );
      case 'question':
        final text = e['text'] as String? ?? '';
        final open = e['state'] != 'closed';
        void answer() => quoteAndGo(context, 'question', '${e['question_id']}', text, who: S.question, when: at, tone: open ? Kind.yellow : Kind.clear);
        return StatusItem(
          kind: open ? Kind.yellow : Kind.clear,
          open: open,
          width: G.agent,
          tag: S.question,
          time: at,
          text: text,
          onTap: answer,
          onLongPress: tap,
          actions: open ? [Disc(Glyph.reply, label: '${S.answer}: $text', onTap: answer)] : const [],
        );
      case 'step':
        final tool = '${e['tool'] ?? ''}', summary = '${e['summary'] ?? ''}';
        final browser = e['browser'] == true && onBrowser != null;
        return StatusItem(
          kind: Kind.clear,
          open: false,
          width: G.agent,
          tag: tool,
          // A step is a record; only a held or failed one says so.
          status: switch (e['state']) { 'held' => S.pending, 'failed' || 'interrupted' => S.failed, _ => null },
          text: summary,
          onTap: () => quoteAndGo(context, 'line', id, '$tool${S.dot}$summary', who: tool, when: at),
          onLongPress: tap,
          actions: browser ? [Disc(Glyph.open, label: '${S.open} ${S.browser}: $summary', onTap: onBrowser!)] : const [],
        );
    }
    return const SizedBox.shrink();
  }
}

/// A held line of a page: a claim waiting on the owner's word. A yellow
/// bubble until settled; answering it opens chat with it quoted.
class Claim extends StatelessWidget {
  const Claim(this.line, {super.key});
  final Json line;
  @override
  Widget build(BuildContext context) {
    final text = line['text'] as String? ?? '';
    final who = [S.heard, if (line['heard_by'] != null) '${line['heard_by']}'].join(S.dot);
    void answer() => quoteAndGo(context, 'line', line['id'] as String, text, who: who, tone: Kind.yellow);
    return StatusItem(
      kind: Kind.yellow,
      open: true,
      tag: who,
      text: text,
      onTap: answer,
      actions: [Disc(Glyph.reply, label: '${S.answer}: $text', onTap: answer)],
    );
  }
}

/// A heard line: blue, a bubble while the row is open and a square once
/// settled; who and when, then the words. Tap quotes it; long-press taps.
class HeardLine extends StatelessWidget {
  const HeardLine({super.key, required this.row, required this.line, this.marked = false, this.nested = true});
  final Json row, line;

  /// Inside a bubble's rim (a tap) the text sits 12 in; on a page, 18.
  final bool nested;

  /// The line nearest a tap carries the tap's mark.
  final bool marked;
  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    final settled = row['settled'] == true;
    final who = [S.heard, if (line['speaker'] != null) '${line['speaker']}'].join(S.dot);
    final text = line['text'] as String? ?? '';
    final at = hm(line['at']);
    return Act(
      label: '$who${S.dot}$text',
      onTap: () => quoteAndGo(context, 'heard', row['id'] as String, text, who: who, when: at, tone: Kind.blue),
      onLongPress: () => m.makeTap(line['at'] as String? ?? row['at'] as String, {'kind': 'heard', 'id': row['id']}),
      shape: Cushion(settled ? square : bubble),
      child: Glass(
        kind: Kind.blue,
        open: !settled,
        padding: EdgeInsets.symmetric(horizontal: settled ? G.squareH : (nested ? G.inner : G.inset), vertical: G.squareV),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Wrap(spacing: G.rim, crossAxisAlignment: WrapCrossAlignment.center, children: [if (marked) const Mark(), Lab(who), Stamp(at)]),
          Body(text),
        ]),
      ),
    );
  }
}

/// Every line of a heard row, nearest the tap marked.
List<Widget> heardLines(Json row, {DateTime? tapAt, bool nested = true}) {
  final lines = (row['lines'] as List? ?? const []).cast<Json>();
  var here = -1;
  if (tapAt != null && lines.isNotEmpty) {
    var best = 1 << 62;
    for (var i = 0; i < lines.length; i++) {
      final d = (when(lines[i]['at'])?.difference(tapAt).inMilliseconds.abs()) ?? best;
      if (d < best) (best, here) = (d, i);
    }
  }
  return [for (final (i, l) in lines.indexed) HeardLine(key: ValueKey('${row['id']}:$i'), row: row, line: l, marked: i == here, nested: nested)];
}

/// A row that opens a day: the day's name, a mark per tap and the date on one
/// line, then its first line or its counts.
class DayRow extends StatelessWidget {
  const DayRow({super.key, required this.date, required this.taps, this.line, this.counts = '', this.ribbon, this.cut, this.live = false});
  final String date;
  final int taps;
  final String? line;
  final String counts;
  final Json? ribbon;
  final DateTime? cut;
  final bool live;
  @override
  Widget build(BuildContext context) {
    final md = live ? '${monthDay(date)}${S.dot}${S.live}' : monthDay(date);
    return Act(
      label: [weekday(date), monthDay(date), if (taps > 0) '$taps ${S.tapsCount}'].join(S.dot),
      onTap: () => push(context, DayPage(date)),
      shape: const Cushion(square),
      child: Glass(
        kind: Kind.clear,
        padding: const EdgeInsets.symmetric(horizontal: G.squareH, vertical: G.squareV),
        child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          Wrap(alignment: WrapAlignment.spaceBetween, crossAxisAlignment: WrapCrossAlignment.center, spacing: G.squareV, children: [
            Lab(weekday(date)),
            Row(mainAxisSize: MainAxisSize.min, spacing: G.rim, children: [
              if (ribbon == null) for (var i = 0; i < taps; i++) const Mark(),
              Stamp(md),
            ]),
          ]),
          if (ribbon != null) Padding(padding: const EdgeInsets.only(top: G.rim), child: Ribbon(ribbon: ribbon, cut: cut)),
          if (line != null && line!.isNotEmpty) Padding(padding: const EdgeInsets.only(top: G.line), child: Body(line!))
          else if (counts.isNotEmpty) Padding(padding: const EdgeInsets.only(top: G.line), child: Lab(counts, color: K.half)),
        ]),
      ),
    );
  }
}

/// The counts a day row shows, zero counts left out.
String dayCounts(Json d) => [
      if ((d['heard'] ?? 0) != 0) '${d['heard']} ${S.heard}',
      if ((d['messages'] ?? 0) != 0) '${d['messages']} ${S.messages}',
      if ((d['open'] ?? 0) != 0) '${d['open']} ${S.openCount}',
    ].join(S.dot);

/// A pushed page arrives (and leaves) by sliding; the wind-and-curl motion of
/// the conventions is stage 3 (gap G052).
Route<R> page<R>(Widget child) => PageRouteBuilder<R>(
      transitionDuration: look.t,
      reverseTransitionDuration: look.t,
      pageBuilder: (_, _, _) => child,
      transitionsBuilder: (context, a, _, c) {
        if (M.reduced(context)) return FadeTransition(opacity: a, child: c);
        return SlideTransition(position: Tween(begin: const Offset(1, 0), end: Offset.zero).animate(CurvedAnimation(parent: a, curve: Curves.ease)), child: c);
      },
    );
