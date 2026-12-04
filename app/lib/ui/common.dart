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
import 'parts.dart';
import 'shape.dart';
import 'stage.dart';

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
        // The content is the space its boxes are placed in: a scroll moves none of them.
        child: SpaceOf(
          child: reverse
              ? ConstrainedBox(
                  constraints: BoxConstraints(minHeight: max(0, box.maxHeight - edge.vertical)),
                  child: Column(mainAxisAlignment: MainAxisAlignment.end, crossAxisAlignment: CrossAxisAlignment.stretch, children: [column]),
                )
              : column,
        ),
      ),
    );
  }
}

/// A pushed page on the stage: its pane, the nav pill and back. [layer]
/// names the page in the scene (its rank orders the motion between pages).
class Frame extends StatelessWidget {
  const Frame({super.key, required this.layer, required this.child});
  final String layer;
  final Widget child;
  @override
  Widget build(BuildContext context) => Scaffold(
        backgroundColor: Colors.transparent,
        body: Stack(children: [Positioned.fill(child: SceneLayer(layer, child: child)), const Chrome()]),
      );
}

/// The nav pill at the top left and, on pushed pages, back at the top right.
/// Only the page on top shows them (the pages under it stay drawn while their
/// boxes blow off).
class Chrome extends StatelessWidget {
  const Chrome({super.key});
  @override
  Widget build(BuildContext context) {
    final pad = MediaQuery.paddingOf(context);
    final route = ModalRoute.of(context);
    final pushed = Navigator.maybeOf(context) != null && (route?.canPop ?? false);
    return Positioned(
      top: pad.top + G.margin,
      left: G.margin,
      right: G.margin,
      child: Offstage(
        offstage: !(route?.isCurrent ?? true),
        child: Stack(alignment: Alignment.centerRight, children: [
          const Align(alignment: Alignment.centerLeft, child: NavPill()),
          if (pushed) const _Back(),
        ]),
      ),
    );
  }
}

/// Back: a 40 slab circle that slides in as its page arrives and out as it
/// leaves, or while the nav is open.
class _Back extends StatefulWidget {
  const _Back();
  @override
  State<_Back> createState() => _BackState();
}

class _BackState extends State<_Back> {
  bool _in = false;
  Animation<double>? _route;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => mounted ? setState(() => _in = true) : null);
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final a = ModalRoute.of(context)?.animation;
    if (a != _route) {
      _route?.removeStatusListener(_status);
      _route = a?..addStatusListener(_status);
    }
  }

  void _status(AnimationStatus s) => mounted ? setState(() {}) : null;

  @override
  void dispose() {
    _route?.removeStatusListener(_status);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final m = AppModel.maybeOf(context);
    final leaving = _route?.status == AnimationStatus.reverse;
    final hide = !_in || leaving || (m?.navOpen ?? false);
    return AnimatedSlide(
      offset: Offset(hide ? (G.back + G.margin) / G.back : 0, 0),
      duration: M.ui(context, M.small),
      curve: Curves.ease,
      child: ExcludeSemantics(
        excluding: hide,
        child: Disc(Glyph.back, size: G.back, label: S.back, onTap: () => Navigator.of(context).maybePop()),
      ),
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
        child: Slab(
          radius: bubble,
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
                    // Spaced evenly across the width, every label at its size and at least the
                    // pill's margin apart (the head's gap to CHAT); at a raised font size the
                    // row, gaps and all, scales down to fit.
                    Expanded(
                      child: Padding(
                        padding: const EdgeInsets.only(left: G.margin),
                        child: LayoutBuilder(
                          builder: (_, row) => FittedBox(
                            fit: BoxFit.scaleDown,
                            child: ConstrainedBox(
                              constraints: BoxConstraints(minWidth: row.maxWidth),
                              child: Row(mainAxisSize: MainAxisSize.min, mainAxisAlignment: MainAxisAlignment.spaceBetween, spacing: G.margin, children: [
                                for (final (i, name) in pages.indexed) _NavItem(i, name),
                              ]),
                            ),
                          ),
                        ),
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


/// A quote as a sent message carries it: an inner box in its source's colour.
Widget? quoteOn(Quote? q) => q == null ? null : QuoteBox(who: q.who, when: q.when, text: q.text, kind: toneOf(q.tone));

/// One request a browser draft holds.
typedef Held = ({String method, String url, String body});

/// A browser draft's held requests, read from its shown text as the server
/// writes it (server/browser Request.Shown): "METHOD URL", its headers, a blank
/// line and its body; the requests one after another, a blank line apart.
List<Held> heldOf(String shown) {
  final line = RegExp(r'^([A-Z]+) ([a-z][a-z0-9+.-]*://\S+)$');
  final out = <Held>[];
  final lines = shown.split('\n');
  String? method, url;
  var body = <String>[];
  var inBody = false;
  void close() {
    if (url != null) out.add((method: method!, url: url, body: body.join('\n').trim()));
  }

  for (final (i, l) in lines.indexed) {
    final m = (i == 0 || lines[i - 1].isEmpty) ? line.firstMatch(l) : null;
    if (m != null) {
      close();
      (method, url, body, inBody) = (m.group(1), m.group(2), <String>[], false);
    } else if (url != null && inBody) {
      body.add(l);
    } else if (url != null && l.isEmpty) {
      inBody = true;
    }
  }
  close();
  return out;
}

/// A URL as a stamp shows it: no scheme.
String bare(String url) => url.replaceFirst(RegExp(r'^[a-z][a-z0-9+.-]*://'), '');

/// Every state the server writes to a draft (server/loop), and nothing else:
/// test/app/test_draft_states_test.dart reads them from the server's source.
enum DraftState { waiting, ran, failed, declined, superseded, released }

/// A draft's state as a status: its colour, open or settled, and its word. Only
/// waiting is open. Released (the loop let it go past the question line) and
/// superseded (the same call drafted again) are closed unsettled: it never ran,
/// and no one turned it down, so it is a clear record. A state this build does
/// not know is never drawn as waiting on the owner.
(Kind, bool, String?) draftState(Object? state) => switch (DraftState.values.asNameMap()[state]) {
      DraftState.waiting => (Kind.yellow, true, S.pending),
      DraftState.ran => (Kind.green, false, S.placed),
      DraftState.declined => (Kind.red, false, S.dropped),
      DraftState.failed => (Kind.red, false, S.failed),
      DraftState.released || DraftState.superseded => (Kind.clear, false, S.dropped),
      null => (Kind.clear, false, null),
    };

/// A draft's step record: run as drafted, changed, turned down (zero counts left out).
String draftRecord(Json e) {
  final rec = e['record'] as Json? ?? const {};
  return [
    for (final (k, w) in const [('as_drafted', S.asDrafted), ('changed', S.changed), ('turned_down', S.turnedDown)])
      if ((rec[k] ?? 0) != 0) '${rec[k]} $w',
  ].join(S.dot);
}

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
    // An owner message keeps the identity it had while queued.
    final key = 'chat:${AppModel.mergeKey(e) ?? (e['client_msg_id'] != null ? 'm:${e['client_msg_id']}' : id)}';
    void tap() => m.makeTap(e['at'] as String, {'kind': 'event', 'id': id});
    switch (e['type']) {
      case 'message':
        final text = e['text'] as String? ?? '';
        final mine = e['from'] == 'owner';
        return Message(
          id: key,
          mine: mine,
          text: text,
          stamp: at,
          quote: mine ? quoteOn(Quote.from(e['quote'])) : null,
          onTap: () => quoteAndGo(context, 'line', id, text, who: mine ? S.you : S.plebian, when: at, tone: mine ? Kind.orange : Kind.clear),
          onLongPress: tap,
        );
      case 'draft':
        final shown = e['shown'] as String? ?? '';
        final (kind, open, word) = draftState(e['state']);
        final held = e['step'] == 'browser_send' ? heldOf(shown) : const <Held>[];
        void discuss() => quoteAndGo(context, 'draft', '${e['draft_id']}', shown, who: S.draft, when: at, tone: kind);
        if (held.isNotEmpty) {
          // A browser draft is a cart: what it would submit, the page it goes
          // to on its stamp row, and the circle to its full view.
          final bodies = [for (final h in held) h.body.isEmpty ? '${h.method} ${bare(h.url)}' : h.body];
          return StatusItem(
            id: key,
            kind: kind,
            open: open,
            width: G.agent,
            tag: S.draft,
            status: word,
            text: bodies.join('\n'),
            source: bare(held.first.url),
            onTap: discuss,
            onLongPress: tap,
            actions: [if (open) Disc(Glyph.open, label: '${S.open}: ${bare(held.first.url)}', onTap: () => push(context, CartPage('${AppModel.mergeKey(e)}')))],
          );
        }
        final step = '${e['step'] ?? ''}';
        return StatusItem(
          id: key,
          kind: kind,
          open: open,
          width: G.agent,
          tag: [S.draft, if (step.isNotEmpty) step].join(S.dot),
          status: word,
          text: shown,
          meta: draftRecord(e),
          onTap: discuss,
          onLongPress: tap,
          actions: [Disc(Glyph.reply, label: '${S.discuss}: ${shown.split('\n').first}', onTap: discuss)],
        );
      case 'question':
        final text = e['text'] as String? ?? '';
        final open = e['state'] != 'closed';
        void answer() => quoteAndGo(context, 'question', '${e['question_id']}', text, who: S.question, when: at, tone: open ? Kind.yellow : Kind.clear);
        return StatusItem(
          id: key,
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
          id: key,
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

/// A cart's full view: everything the draft would send, exactly as shown, its
/// step's record, and the page it goes to on the stamp row with the circle
/// that discusses it. Only the owner's own words in chat place or drop it.
class CartPage extends StatelessWidget {
  const CartPage(this.draft, {super.key});

  /// The draft's merge key in the thread, so the page follows its state.
  final String draft;
  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    final e = m.thread.where((x) => AppModel.mergeKey(x) == draft).firstOrNull;
    if (e == null) return const Frame(layer: 'cart', child: SizedBox.shrink());
    final shown = e['shown'] as String? ?? '';
    final held = heldOf(shown);
    final (kind, open, word) = draftState(e['state']);
    void discuss() => quoteAndGo(context, 'draft', '${e['draft_id']}', shown, who: S.draft, when: stamp(e['at']), tone: kind);
    return Frame(
      layer: 'cart',
      child: Pane(children: [
        StatusItem(
          id: 'browser:order',
          kind: kind,
          open: open,
          tag: S.draft,
          status: word,
          text: shown,
          meta: draftRecord(e),
          source: held.isEmpty ? '' : bare(held.first.url),
          actions: [Disc(Glyph.reply, label: '${S.discuss}: ${held.isEmpty ? shown.split('\n').first : bare(held.first.url)}', onTap: discuss)],
        ),
      ]),
    );
  }
}

/// A held line of a page: a claim waiting on the owner's word. A yellow
/// bubble until settled; answering it opens chat with it quoted.
class Claim extends StatelessWidget {
  const Claim(this.line, {super.key, this.id});
  final Json line;
  final String? id;
  @override
  Widget build(BuildContext context) {
    final text = line['text'] as String? ?? '';
    final who = [S.heard, if (line['heard_by'] != null) '${line['heard_by']}'].join(S.dot);
    void answer() => quoteAndGo(context, 'line', line['id'] as String, text, who: who, tone: Kind.yellow);
    return StatusItem(
      id: id,
      kind: Kind.yellow,
      open: true,
      tag: who,
      text: text,
      onTap: answer,
      actions: [Disc(Glyph.reply, label: '${S.answer}: $text', onTap: answer)],
    );
  }
}

/// A heard line: blue, a bubble while its row is open and a square once
/// settled; who and when, then the words. Tap quotes it; long-press taps.
/// Inside a tap it names only the speaker (the colour says heard); it is read
/// "heard · speaker" wherever it is.
class HeardLine extends StatelessWidget {
  const HeardLine({super.key, required this.row, required this.line, this.marked = false, this.nested = true});
  final Json row, line;

  /// Inside a bubble's rim (a tap).
  final bool nested;

  /// The line nearest a tap carries the tap's mark.
  final bool marked;
  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    final settled = row['settled'] == true;
    final speaker = line['speaker'] == null ? null : '${line['speaker']}';
    final who = [S.heard, ?speaker].join(S.dot);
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
        padding: EdgeInsets.symmetric(horizontal: settled ? G.squareH : (nested ? G.inner : G.inset), vertical: nested ? G.rim : G.squareV),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Wrap(spacing: G.rim, crossAxisAlignment: WrapCrossAlignment.center, children: [
            if (marked) const Mark(),
            Lab(nested ? (speaker ?? S.heard) : who),
            Stamp(at),
          ]),
          Padding(padding: const EdgeInsets.only(top: G.line), child: Body(text)),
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
/// line, then its line (the first of its entry, else its first tap's).
class DayRow extends StatelessWidget {
  const DayRow({super.key, required this.date, required this.taps, this.line});
  final String date;
  final int taps;
  final String? line;
  @override
  Widget build(BuildContext context) => Act(
        label: [weekday(date), monthDay(date), if (taps > 0) '$taps ${S.tapsCount}'].join(S.dot),
        onTap: () => push(context, DayPage(date)),
        shape: const Cushion(square),
        child: Glass(
          kind: Kind.clear,
          id: 'days:$date',
          padding: const EdgeInsets.symmetric(horizontal: G.squareH, vertical: G.squareV),
          child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            Wrap(alignment: WrapAlignment.spaceBetween, crossAxisAlignment: WrapCrossAlignment.center, spacing: G.squareV, children: [
              Lab(weekday(date)),
              Row(mainAxisSize: MainAxisSize.min, spacing: G.rim, children: [for (var i = 0; i < taps; i++) const Mark(), Stamp(monthDay(date))]),
            ]),
            if (line != null && line!.isNotEmpty) Padding(padding: const EdgeInsets.only(top: G.line), child: Body(line!)),
          ]),
        ),
      );
}

/// A page's line, as a day row shows it: the first line of its entry, else the
/// title of its first titled tap.
String pageLine(Json p) {
  final entry = (p['entry'] as List? ?? const []).cast<Json>();
  if (entry.isNotEmpty && '${entry.first['text'] ?? ''}'.isNotEmpty) return '${entry.first['text']}';
  final taps = (p['taps'] as List? ?? const []).cast<Json>();
  return taps.map((t) => '${t['title'] ?? ''}').firstWhere((t) => t.isNotEmpty, orElse: () => '');
}

/// A pushed page: its boxes arrive as curling stones while the page under it
/// is blown off (the stage moves them; the route itself does not slide). The
/// page under stays drawn while its boxes leave; a popped page stays until its
/// boxes have left the screen. With reduced motion the page fades.
Route<R> page<R>(Widget child) => _StageRoute<R>(child);

class _StageRoute<R> extends PageRouteBuilder<R> {
  _StageRoute(Widget child)
      : super(
          opaque: false,
          transitionDuration: look.t,
          reverseTransitionDuration: look.t,
          pageBuilder: (_, _, _) => child,
          transitionsBuilder: (context, a, _, c) => M.reduced(context) ? FadeTransition(opacity: a, child: c) : c,
        );

  @override
  AnimationController createAnimationController() =>
      _HeldBack(duration: transitionDuration, reverseDuration: reverseTransitionDuration, debugLabel: debugLabel, vsync: navigator!, gone: _gone);

  /// Popped, it is done once none of its pages is still drawn.
  bool _gone() {
    final nav = navigator;
    final scene = nav == null ? null : SceneScope.of(nav.context);
    return (scene?.layers ?? const <PageLayer>[]).every((l) => l.route != this || (!l.live.value && !l.live.hold));
  }
}

/// Reverses over its duration, then holds at the end until [gone] says so
/// (the route is removed when its animation is dismissed).
class _HeldBack extends AnimationController {
  _HeldBack({super.duration, super.reverseDuration, super.debugLabel, required super.vsync, required this.gone});
  final bool Function() gone;

  @override
  TickerFuture reverse({double? from}) {
    if (from != null) value = from;
    final s = (reverseDuration ?? duration!).inMicroseconds / 1e6;
    return animateBackWith(_Leaving(value, s, gone));
  }
}

class _Leaving extends Simulation {
  _Leaving(this.from, this.seconds, this.gone);
  final double from, seconds;
  final bool Function() gone;
  @override
  double x(double t) => max(0, from * (1 - t / seconds));
  @override
  double dx(double t) => t < seconds ? -from / seconds : 0;
  @override
  bool isDone(double t) => t >= seconds && gone();
}
