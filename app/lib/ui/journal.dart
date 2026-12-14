// Journal (days, taps, search), the day page and the heard day behind its
// door, and the tap: a grow bubble with its audio, the talk around it and the
// owner's note.
import 'dart:async';
import 'dart:typed_data';

import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../model.dart';
import '../services.dart';
import '../strings.dart';
import 'common.dart';
import 'glyph.dart';
import 'kit.dart';
import 'parts.dart';
import 'shape.dart';
import 'stage.dart';

/// Journal: two pages of the stage, days and taps, each under the toggle
/// and the search field (the same two boxes on both, so they stay put).
class JournalPane extends StatelessWidget {
  const JournalPane({super.key, required this.shown});
  final bool shown;

  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    return Stack(children: [
      for (final taps in const [false, true])
        Positioned.fill(
          child: Shown(
            on: shown && m.journalTaps == taps,
            child: SceneLayer(taps ? 'taps' : 'days', shown: shown && m.journalTaps == taps, child: _Journal(taps: taps)),
          ),
        ),
    ]);
  }
}

class _Journal extends StatelessWidget {
  const _Journal({required this.taps});
  final bool taps;

  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    // Search runs as the owner types.
    return ValueListenableBuilder(
      valueListenable: m.search,
      builder: (context, v, _) {
        final q = v.text.trim();
        final Widget body;
        if (q.isNotEmpty) {
          body = Loaded('/v1/search', query: {'q': q}, builder: (c, r) => _Results(r, onTap: m.search.clear));
        } else if (taps) {
          body = Loaded('/v1/taps', builder: (c, r) => _Stack([for (final t in (r['taps'] as List? ?? const []).cast<Json>()) TapGrow(t, key: ValueKey('taps:${t['id']}'), withDay: true)]));
        } else {
          body = Loaded('/v1/days', builder: (c, r) => _Stack([
                for (final d in (r['days'] as List? ?? const []).cast<Json>())
                  DayRow(key: ValueKey('days:${d['date']}'), date: d['date'] as String? ?? '', taps: (d['taps'] as num? ?? 0).toInt(), line: d['line'] as String?),
              ]));
        }
        return Pane(children: [
          Row(spacing: G.rim, children: [
            Toggle(
              id: 'journal:tabs',
              state: taps ? S.taps : S.days,
              swapLabel: taps ? S.showDays : S.showTaps,
              onSwap: () => m.showJournal(taps: !taps),
            ),
            Expanded(child: Field(id: 'journal:find', leading: Glyph.find, label: S.search, placeholder: S.searchPh, controller: m.search)),
          ]),
          body,
        ]);
      },
    );
  }
}

/// Boxes stacked with the density's gap.
class _Stack extends StatelessWidget {
  const _Stack(this.children);
  final List<Widget> children;
  @override
  Widget build(BuildContext context) => Column(crossAxisAlignment: CrossAxisAlignment.stretch, spacing: look.gap, children: children);
}

/// Search over both bodies and the taps: square rows coloured by source (the
/// owner's words orange, Plebian's clear, heard blue, a tap clear with its
/// mark), under a header that counts each body.
class _Results extends StatelessWidget {
  const _Results(this.r, {required this.onTap});
  final Json r;

  /// A tap's row leaves the search for the tap itself.
  final VoidCallback onTap;
  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    final said = r['thread'] as Json? ?? const {}, heard = r['heard'] as Json? ?? const {}, taps = r['taps'] as Json? ?? const {};
    void day(Json h) {
      // shortcut: a v0.1.3 box names no day, so the phone's own clock stands in (its zone, not
      // the box's); drop it when no box older than the hit's `day` is left to roll back to.
      final t = when(h['at']);
      final d = h['day'] ?? (t == null ? null : ymd(t.hour < 4 ? DateTime(t.year, t.month, t.day - 1) : t));
      if (d is String) push(context, DayPage(d));
    }

    Widget row(Json h, {required Kind kind, required String label, required VoidCallback open, bool tap = false}) {
      final text = h['text'] as String? ?? '';
      return Act(
        label: [if (tap) S.tap, if (label.isNotEmpty) label, text].join(S.dot),
        onTap: open,
        shape: const Cushion(square),
        child: Glass(
          kind: kind,
          padding: const EdgeInsets.symmetric(horizontal: G.squareH, vertical: G.squareV),
          child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            Wrap(spacing: G.rim, crossAxisAlignment: WrapCrossAlignment.center, children: [if (tap) const Mark(), if (label.isNotEmpty) Lab(label), Stamp(hmDow(h['at']))]),
            Padding(padding: const EdgeInsets.only(top: G.line), child: Body(text)),
          ]),
        ),
      );
    }

    final counts = [
      if ((said['count'] ?? 0) != 0) '${said['count']} ${S.said}',
      if ((heard['count'] ?? 0) != 0) '${heard['count']} ${S.heard}',
    ].join(S.dot);
    return _Stack([
      PageHead(title: S.search, trailing: counts.isEmpty ? null : Lab(counts)),
      for (final h in (said['hits'] as List? ?? const []).cast<Json>())
        h['who'] == 'owner'
            ? row(h, kind: Kind.orange, label: S.you, open: () => day(h))
            : row(h, kind: Kind.clear, label: S.plebian, open: () => day(h)),
      for (final h in (heard['hits'] as List? ?? const []).cast<Json>())
        row(h, kind: Kind.blue, label: [S.heard, if (h['who'] != null) '${h['who']}'].join(S.dot), open: () => day(h)),
      for (final h in (taps['hits'] as List? ?? const []).cast<Json>())
        row(h, kind: Kind.clear, label: '', tap: true, open: () {
          onTap();
          m.openTap('${h['id']}');
        }),
    ]);
  }
}

/// A day: its header with the day by the hour, the entry, the claims waiting
/// on the owner, the day's taps and messages in time order, and the heard day
/// behind a door.
class DayPage extends StatelessWidget {
  const DayPage(this.date, {super.key});
  final String date;
  @override
  Widget build(BuildContext context) => Frame(layer: 'day', child: Loaded('/v1/days/$date', builder: (c, p) => _Day(date, p)));
}

class _Day extends StatelessWidget {
  const _Day(this.date, this.p);
  final String date;
  final Json p;
  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    final heard = (p['heard'] as List? ?? const []).cast<Json>();
    final entry = (p['entry'] as List? ?? const []).cast<Json>();
    final settled = entry.where((l) => l['held'] != true).toList();
    final ribbon = p['ribbon'] as Json? ?? const {};
    final talk = (ribbon['hours'] as List? ?? const []).any((h) => ((h as Json)['seconds'] as num? ?? 0) > 0) || (ribbon['taps'] as List? ?? const []).isNotEmpty;
    final items = <(DateTime, Widget)>[
      for (final t in (p['taps'] as List? ?? const []).cast<Json>())
        if (when(t['at']) != null) (when(t['at'])!, TapGrow(t, key: ValueKey('day:$date:t${t['id']}'), on: 'day:$date')),
      for (final e in (p['thread'] as List? ?? const []).cast<Json>())
        if (e['type'] == 'message' && when(e['at']) != null)
          (
            when(e['at'])!,
            Message(
              key: ValueKey('day:$date:e${e['id']}'),
              id: 'day:$date:e${e['id']}',
              mine: e['from'] == 'owner',
              text: e['text'] as String? ?? '',
              stamp: sourced(hm(e['at']), e),
              onTap: () => quoteAndGo(context, 'line', e['id'] as String, e['text'] as String? ?? '',
                  who: e['from'] == 'owner' ? S.you : S.plebian, when: stamp(e['at']), tone: e['from'] == 'owner' ? Kind.orange : Kind.clear),
              onLongPress: () => m.makeTap(e['at'] as String, {'kind': 'event', 'id': e['id']}),
            ),
          ),
    ]..sort((a, b) => a.$1.compareTo(b.$1));
    return Pane(children: [
      PageHead(
        id: 'day:$date:head',
        title: weekday(p['date'] ?? date),
        trailing: Stamp(monthDay(p['date'] ?? date)),
        below: [if (talk) Ribbon(ribbon: ribbon, cut: when(p['cut']))],
      ),
      if (settled.isNotEmpty)
        LayoutBuilder(
          builder: (context, c) => Align(
            alignment: Alignment.centerLeft,
            child: ConstrainedBox(
              constraints: BoxConstraints(maxWidth: c.maxWidth * G.agent),
              child: Glass(
                kind: Kind.clear,
                id: 'day:$date:entry',
                padding: const EdgeInsets.symmetric(horizontal: G.squareH, vertical: G.squareV),
                child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                  for (final l in settled)
                    Act(
                      label: l['text'] as String? ?? '',
                      onTap: () => quoteAndGo(context, 'line', l['id'] as String, l['text'] as String? ?? '', who: weekday(p['date'] ?? date)),
                      shape: const RoundedRectangleBorder(),
                      child: Body(l['text'] as String? ?? ''),
                    ),
                ]),
              ),
            ),
          ),
        ),
      for (final (i, l) in entry.where((l) => l['held'] == true).indexed) Claim(l, id: 'day:$date:c$i'),
      for (final (_, w) in items) w,
      if (heard.isNotEmpty) Door(id: 'day:$date:heard', title: S.heardTitle, count: heard.length, onTap: () => push(context, HeardPage(date))),
    ]);
  }
}

/// The heard day: every heard row of the day, its lines blue.
class HeardPage extends StatelessWidget {
  const HeardPage(this.date, {super.key});
  final String date;
  @override
  Widget build(BuildContext context) => Frame(
        layer: 'heard',
        child: Loaded('/v1/days/$date', builder: (c, p) => Pane(children: [
              PageHead(id: 'heard:$date:head', title: S.heardTitle, trailing: Stamp(dateOf(date) == null ? '' : '${dow(dateOf(date)!)} ${monthDay(date)}')),
              for (final r in (p['heard'] as List? ?? const []).cast<Json>()) ...heardLines(r, nested: false),
            ])),
      );
}

/// A tap: a grow bubble with its mark, time, how it was made and its line
/// (tapping the line quotes it); open, its audio, the talk around it (the
/// nearest line marked), the owner's note and the note field.
class TapGrow extends StatelessWidget {
  const TapGrow(this.t, {super.key, this.withDay = false, this.on = 'taps'});
  final Json t;
  final bool withDay;

  /// The page it is on: its identity there is `[on]:t<id>`, or `taps:<id>` in Journal.
  final String on;

  String get id => on == 'taps' ? 'taps:${t['id']}' : '$on:t${t['id']}';

  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    final title = t['title'] as String? ?? '';
    final how = t['how'] == 'omi' ? S.viaOmi : S.viaApp;
    final time = withDay ? hmDow(t['at']) : hm(t['at']);
    final open = m.tapsOpen.contains(id);
    return Grow(
      id: id,
      title: title,
      open: open,
      onToggle: () => m.toggleTap(id),
      header: Act(
        label: '${S.discuss}: $title',
        onTap: () => quoteAndGo(context, 'tap', t['id'] as String, title, who: S.tap, when: stamp(t['at']), tone: Kind.green),
        shape: const RoundedRectangleBorder(),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(spacing: G.rim, children: [const Mark(), Stamp('$time${S.dot}$how')]),
          Padding(padding: const EdgeInsets.only(top: G.line), child: Body(title)),
        ]),
      ),
      children: () => [Loaded('/v1/taps/${t['id']}', builder: (c, full) => _TapBody(full))],
    );
  }
}

class _TapBody extends StatefulWidget {
  const _TapBody(this.t);
  final Json t;
  @override
  State<_TapBody> createState() => _TapBodyState();
}

class _TapBodyState extends State<_TapBody> {
  late final _note = TextEditingController();

  /// The tap's note as the owner last left it (the API keeps one).
  late String _kept = widget.t['note'] as String? ?? '';

  @override
  void dispose() {
    _note.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    final t = widget.t;
    final at = when(t['at']);
    final stretch = t['stretch'] as Json?;
    final title = t['title'] as String? ?? '';
    void save() {
      final text = _note.text.trim();
      if (text.isEmpty) return;
      m.link.outbox.add('PATCH', '/v1/taps/${t['id']}', {'note': text});
      setState(() => _kept = text);
      _note.clear();
    }

    // Inside the tap the waveform and the talk sit level with its words, 12 in
    // from the rim; the note field spans rim to rim.
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, spacing: G.rim, children: [
      if (stretch?['blob'] is String) Padding(padding: const EdgeInsets.only(left: G.inner), child: StretchPlayer(stretch!['blob'] as String, title: title)),
      if (stretch != null)
        for (final w in heardLines(stretch, tapAt: at)) Padding(padding: const EdgeInsets.symmetric(horizontal: G.inner), child: w),
      // The note is the owner's words: an orange square on the right.
      if (_kept.isNotEmpty)
        Padding(
          padding: const EdgeInsets.only(right: G.inner),
          child: LayoutBuilder(
            builder: (context, c) => Align(
              alignment: Alignment.centerRight,
              child: ConstrainedBox(
                constraints: BoxConstraints(maxWidth: c.maxWidth * G.agent),
                child: Glass(kind: Kind.orange, padding: const EdgeInsets.symmetric(horizontal: G.squareH, vertical: G.rim), child: Body(_kept)),
              ),
            ),
          ),
        ),
      Field(
        label: S.note,
        placeholder: S.notePh,
        controller: _note,
        nested: true,
        lines: null,
        capitalize: true,
        onSubmitted: (_) => save(),
        actions: [Disc(Glyph.check, label: '${S.saveNote}: $title', onTap: save)],
      ),
    ]);
  }
}

/// The stretch's audio: a hatched waveform of its Opus packet sizes, the
/// vivid playhead while it plays, and its play circle.
class StretchPlayer extends StatefulWidget {
  const StretchPlayer(this.sha, {super.key, required this.title});
  final String sha, title;
  @override
  State<StretchPlayer> createState() => _StretchPlayerState();
}

class _StretchPlayerState extends State<StretchPlayer> {
  Uint8List? _ogg;
  List<double> _levels = const [];
  double _at = 0;
  StreamSubscription? _sub;
  late AppModel _m;

  // The reference's waveform: 40 bars.
  static const _bars = 40;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _m = AppModel.of(context);
    if (_ogg != null) return;
    final m = _m;
    _sub ??= m.player.progress.listen((v) => mounted && m.playing == widget.sha ? setState(() => _at = v) : null);
    m.api.bytes('/v1/blobs/${widget.sha}').then((b) {
      if (!mounted) return;
      final sizes = oggPacketSizes(b);
      final levels = <double>[];
      if (sizes.isNotEmpty) {
        final per = (sizes.length / _bars).ceil();
        final buckets = [for (var i = 0; i < sizes.length; i += per) sizes.skip(i).take(per).reduce((a, b) => a + b) / per];
        final top = buckets.reduce((a, b) => a > b ? a : b);
        levels.addAll(buckets.map((v) => top == 0 ? 0.0 : v / top));
      }
      setState(() {
        _ogg = b;
        _levels = levels;
      });
    }, onError: (_) {});
  }

  @override
  void dispose() {
    _sub?.cancel();
    if (_m.playing == widget.sha) {
      _m.player.pause();
      _m.playing = null;
    }
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    final playing = m.playing == widget.sha;
    return Row(spacing: G.rim, children: [
      Expanded(child: ExcludeSemantics(child: Hatch(_levels, at: playing ? _at : null))),
      Disc(
        playing ? Glyph.pause : Glyph.play,
        label: '${playing ? S.pause : S.play}: ${widget.title}',
        selected: playing,
        onTap: () {
          final ogg = _ogg;
          if (playing) {
            m.player.pause();
            m.play(null);
          } else if (ogg != null) {
            m.player.play(ogg);
            setState(() => _at = 0);
            m.play(widget.sha);
          }
        },
      ),
    ]);
  }
}
