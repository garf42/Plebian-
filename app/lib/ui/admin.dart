// Omi (the pendant's state and pairing), Settings (proposals, model, pair,
// feeds, system, spend), and first-run pairing.
import 'dart:async';

import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';
import 'package:mobile_scanner/mobile_scanner.dart';

import '../api.dart';
import '../device/tailnet.dart';
import '../link.dart';
import '../model.dart';
import '../node.dart';
import '../services.dart';
import '../strings.dart';
import 'common.dart';
import 'glyph.dart';
import 'kit.dart';
import 'parts.dart';
import 'shape.dart';

// --- Omi ---------------------------------------------------------------------------

/// The Omi as the server last heard of it, and the pendants in range.
class OmiPane extends StatefulWidget {
  const OmiPane({super.key});
  @override
  State<OmiPane> createState() => _OmiPaneState();
}

class _OmiPaneState extends State<OmiPane> {
  bool _scan = false;
  final _found = <String, String>{};
  StreamSubscription? _sub;

  void _toggle(AppModel m) {
    setState(() => _scan = !_scan);
    _sub?.cancel();
    _sub = null;
    if (!_scan && m.omi.sim == null) m.omi.stopScan().catchError((_) {});
    if (_scan && m.omi.sim == null) {
      _sub = m.omi.scan().listen((d) => mounted ? setState(() => _found[d.$1] = d.$2) : null, onError: (_) {});
    }
  }

  @override
  void dispose() {
    if (_sub != null) {
      _sub!.cancel();
      _stop?.call().catchError((_) {});
    }
    super.dispose();
  }

  Future<void> Function()? _stop;

  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    _stop = m.omi.stopScan;
    final o = m.omiState ?? const {};
    final word = switch (o['state']) { 'live' => S.live, 'syncing' => S.syncing, 'out_of_range' => S.outOfRange, _ => '' };
    final connected = const {'live', 'syncing'}.contains(o['state']);
    final charging = connected && o['charging'] == true;
    final state = charging ? '$word${S.dot}${S.charging}' : word;
    // A level is the Battery Service's 0 to 100, -1 before one is read; on the dock it is the
    // level the firmware holds (omi@2fd0a9d battery.c battery_soc_policy), not the charge.
    final battery = switch (o['battery']) { final num b when b >= 0 && b <= 100 && !charging => b, _ => null };
    final waiting = (o['waiting_files'] as num? ?? 0).toInt();
    final found = m.omi.sim != null ? {m.omi.sim.toString(): S.omi} : _found;
    return Pane(children: [
      PageHead(
        id: 'omi:head',
        title: S.omi,
        trailing: Row(mainAxisSize: MainAxisSize.min, spacing: G.rim, children: [if (connected) const Dot(K.live), if (state.isNotEmpty) Lab(state)]),
        below: [
          if (battery != null || o['firmware'] != null || waiting > 0)
            KV(inset: 0, [
              if (battery != null)
                (
                  S.battery,
                  Row(spacing: G.inner, children: [
                    Expanded(child: Level(battery / 100, label: '${S.battery} $battery%')),
                    Lab('$battery%'),
                  ])
                ),
              if (o['firmware'] != null) (S.firmware, Lab('${o['firmware']}')),
              if (waiting > 0) (S.waiting, Lab('$waiting')),
            ]),
        ],
      ),
      Grow(
        id: 'omi:pendants',
        title: S.pendants,
        open: _scan,
        onToggle: () => _toggle(m),
        children: () => [
          for (final MapEntry(key: id, value: name) in found.entries)
            Glass(
              kind: Kind.clear,
              open: true,
              padding: const EdgeInsets.fromLTRB(G.inner, G.rim, G.rim, G.rim),
              child: Row(spacing: G.inner, children: [
                Expanded(child: Wrap(spacing: G.rim, crossAxisAlignment: WrapCrossAlignment.center, children: [Lab(name), Stamp(id)])),
                Disc(Glyph.check, label: '${S.pair}: $name', onTap: () {
                  m.omi.sim != null ? m.omi.attachSim() : m.omi.choose(id);
                  _toggle(m);
                }),
              ]),
            ),
        ],
      ),
      if (m.link.firmware case final f?) _Firmware(f),
    ]);
  }
}

/// The release's Omi firmware package (n.firmware), shown only while it installs or while the
/// install could start (Link.firmware): offered on the link up now to an Omi of the model and
/// firmware revision it is built from, on a measured bootloader the package's tag approves,
/// that does not run it yet (Link.checkFirmware): Plebian's build of
/// that revision, the circle that installs it over Bluetooth as Omi's app does (on a battery
/// Omi's app would start an update on), and while it installs, the upload as a level.
class _Firmware extends StatelessWidget {
  const _Firmware(this.f);
  final FirmwareOffer f;

  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    final pct = (f.progress * 100).round();
    final omi = m.link.omi;
    return Grow(
      id: 'omi:firmware',
      title: S.firmware,
      open: m.settingsOpen.contains('firmware'),
      onToggle: () => m.toggleSection('firmware'),
      children: () => [
        Glass(
          kind: Kind.clear,
          open: true,
          padding: const EdgeInsets.fromLTRB(G.inner, G.rim, G.rim, G.rim),
          child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, spacing: G.rim, children: [
            Row(spacing: G.inner, children: [
              Expanded(child: Lab('${S.plebian}${S.dot}${f.version}')),
              if (f.installing)
                Lab(S.installing)
              else ...[
                if (f.failed) Lab(S.failed),
                if (f.batteryAllows(omi?.battery ?? -1, omi?.charging))
                  Disc(Glyph.check, label: '${S.install}: ${S.firmware} ${f.version}', onTap: () => m.link.installFirmware()),
              ],
            ]),
            if (f.installing)
              Padding(
                padding: const EdgeInsets.only(right: G.inner - G.rim),
                child: Row(spacing: G.inner, children: [
                  Expanded(child: Level(f.progress, label: '${S.installing} $pct%')),
                  Lab('$pct%'),
                ]),
              ),
          ]),
        ),
      ],
    );
  }
}

// --- Settings ---------------------------------------------------------------------------

const _lanes = {'breakage': S.breakage, 'security': S.security, 'ideas': S.idea};

/// A brief item the owner has decided (API.md: GET /v1/week).
const _decided = {'approved', 'skipped', 'deployed'};
bool _isDecided(Json b) => _decided.contains(b['state']);

/// A decided item's colour and word: skipped is denied, red; the rest stand, green.
(Kind, String) _decision(Json b) => b['state'] == 'skipped' ? (Kind.red, S.denied) : (Kind.green, S.approved);

/// The fields each setup form posts and the endpoint it posts to.
const _forms = <String, (String, List<(String, String, bool)>)>{
  'storage': ('/v1/setup/storage', [('endpoint', S.endpoint, false), ('bucket', S.bucket, false), ('key', S.key, false), ('secret', S.secret, true), ('region', S.region, false)]),
  'backups': ('/v1/setup/backups', [('second_disk', S.secondDisk, false), ('offsite', S.offsite, false)]),
  'updates': ('/v1/setup/updates', [('github_token', S.githubToken, true), ('mechanic', S.mechanic, false)]),
  'texts': ('/v1/setup/texts', [('cookies', S.cookies, true)]),
};

const _names = {
  'texts': S.texts, 'storage': S.storage, 'backups': S.backups, 'updates': S.updates,
};

/// A status string with a time in it, as (words, time).
(String, String) splitTime(Object? s) {
  final text = '${s ?? ''}';
  final m = RegExp(r'\d{4}-\d\d-\d\dT[\d:.]+(Z|[+-]\d\d:?\d\d)?').firstMatch(text);
  if (m == null) return (text, '');
  final at = when(m.group(0));
  final words = text.replaceRange(m.start, m.end, '').replaceAll(RegExp(r'\s*:\s*$|^\s*|\s+(?=\s)'), '').trim();
  return (words.replaceAll(RegExp(r'\s*:\s*'), S.dot).replaceAll(RegExp(r'(\s·\s)+$'), ''), at == null ? '' : '${hm(at)}${S.dot}${S.months[at.month - 1]} ${at.day}');
}

/// Token counts: 120340 → 120.3K.
String figure(Object? n) {
  final v = (n as num? ?? 0).toDouble();
  if (v < 1000) return v.toStringAsFixed(0);
  final k = (v / 1000).toStringAsFixed(1);
  return '${k.endsWith('.0') ? k.substring(0, k.length - 2) : k}${S.thousand}';
}

/// A section's one status line: the key at half black on the left, its value
/// on the right (Pair's "paired", Model's model).
class _StatusRow extends StatelessWidget {
  const _StatusRow(this.k, this.v);
  final String k, v;
  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.symmetric(horizontal: G.inner),
        child: Wrap(alignment: WrapAlignment.spaceBetween, spacing: G.squareV, children: [Lab(k, color: K.half), Lab(v)]),
      );
}

class SettingsPane extends StatelessWidget {
  const SettingsPane({super.key});

  @override
  Widget build(BuildContext context) => Loaded('/v1/week', builder: (c, w) {
        final m = AppModel.of(c);
        Widget section(String id, String title, List<Widget> Function() children, {bool textEnd = false}) => Grow(
            id: 'set:h:$id', title: title, textEnd: textEnd, open: m.settingsOpen.contains(id), onToggle: () => m.toggleSection(id), children: children);
        final brief = (w['brief'] as List? ?? const []).cast<Json>();
        final health = (w['health'] as Json?) ?? const {};
        final spend = (w['spend'] as List? ?? const []).cast<Json>();
        return Loaded('/v1/setup', builder: (c, s) {
          // Only the cards the server lists are drawn (G314): a server of another version
          // draws nothing it does not serve.
          final cards = {for (final card in (s['cards'] as List? ?? const []).cast<Json>()) card['id'] as String: card};
          String status(String id) => '${cards[id]?['status'] ?? ''}';
          final boxKey = when(cards['pair']?['box_key_expires'])?.toLocal();
          return Pane(children: [
            _Proposals(brief),
            section('model', S.model, () => [_StatusRow(S.model, status('model')), _Model(cards['model'] ?? const {})]),
            section('pair', S.pair, () => [
                  _StatusRow(S.paired, status('pair')),
                  if (boxKey != null) KV([(S.boxKeyExpires, Stamp(longDate(boxKey)))]),
                  if (Pairing.of(c)?.node?.node != null) const _Tailnet(nested: true),
                  const _PairField(nested: true),
                ]),
            if (cards.containsKey('texts'))
              section('feeds', S.feeds, () => [
                    KV([
                      (_names['texts']!, () {
                        final (words, t) = splitTime(status('texts'));
                        // The emoji Google asks the owner to tap on the phone, drawn as the card carries it.
                        final emoji = '${cards['texts']?['emoji'] ?? ''}';
                        return Val(emoji.isEmpty ? words : '$words${S.dot}$emoji', stamp: t);
                      }()),
                    ]),
                    const _SetupForm('texts'),
                  ]),
            if (cards['door'] case final door?) section('claude', S.claude, () => [_Door(door)]),
            section('system', S.system, () {
              final disk = health['disk'] is Json ? health['disk'] as Json : null;
              final model = health['model'] is Json ? health['model'] as Json : null;
              final (backup, backupAt) = splitTime(health['backup']);
              final (restore, restoreAt) = splitTime(health['restore_drill']);
              return [
                KV([
                  (S.server, Loaded('/v1/version', builder: (c, v) => Lab('${v['version'] ?? ''}${S.dot}${'${v['commit'] ?? ''}'.padRight(7).substring(0, 7).trim()}'))),
                  (
                    S.storage,
                    Lab([
                      status('storage'),
                      if (disk?['free_bytes'] is num) '${((disk!['free_bytes'] as num) / 1e9).toStringAsFixed(1)} ${S.gb}',
                      if (disk?['days_left'] is num) '${disk!['days_left']} ${S.daysUnit}',
                    ].where((x) => x.isNotEmpty).join(S.dot))
                  ),
                  (S.backup, Val(backup, stamp: backupAt)),
                  (S.restore, Val(restore, stamp: restoreAt)),
                  if (cards.containsKey('updates')) (S.updates, Lab(status('updates'))),
                  if (model != null)
                    (
                      S.model,
                      '${model['last_failure'] ?? ''}'.isNotEmpty
                          ? Val(S.failed, stamp: splitTime(model['last_failure']).$2)
                          : Val(S.answered, stamp: splitTime(model['last_answer']).$2)
                    ),
                ]),
                for (final id in const ['storage', 'backups', 'updates'])
                  if (cards.containsKey(id)) _SetupForm(id),
              ];
            }),
            section('spend', S.spend, textEnd: true, () {
              final models = <String>{for (final x in spend) '${x['model'] ?? ''}'};
              return [
                for (final mo in models) ...[
                  Padding(padding: const EdgeInsets.symmetric(horizontal: G.inner), child: Lab(mo, color: K.half)),
                  Padding(
                    padding: const EdgeInsets.symmetric(horizontal: G.inner),
                    child: Table(
                      columnWidths: const {0: IntrinsicColumnWidth(), 1: FlexColumnWidth(), 2: FlexColumnWidth(), 3: FlexColumnWidth()},
                      children: [
                        TableRow(children: [const SizedBox.shrink(), for (final h in const [S.tokensIn, S.tokensOut, S.cached]) Padding(padding: const EdgeInsets.only(left: G.kvCol), child: Lab(h, color: K.half))]),
                        for (final x in spend.where((x) => '${x['model'] ?? ''}' == mo))
                          TableRow(children: [
                            Padding(padding: const EdgeInsets.only(top: G.kvRow), child: Stamp(monthDay(x['day']), color: K.half)),
                            for (final k in const ['in', 'out', 'cached'])
                              Padding(padding: const EdgeInsets.only(top: G.kvRow, left: G.kvCol), child: Lab(figure(x[k]))),
                          ]),
                      ],
                    ),
                  ),
                ],
              ];
            }),
          ]);
        });
      });
}

/// Proposals: the brief's pending items, each waiting on the owner's signed
/// word, counted on the badge; a decided item sweeps to its colour and is
/// consumed into the archive door, whose count goes up.
class _Proposals extends StatefulWidget {
  const _Proposals(this.brief);
  final List<Json> brief;
  @override
  State<_Proposals> createState() => _ProposalsState();
}

/// The consume under way: which item, the room it leaves (its height and the
/// gap), how far it travels to the door, and how far along it is.
typedef _Slide = ({String id, double d, double travel, double p});

class _ProposalsState extends State<_Proposals> {
  /// Items pending when last shown, so a decision is seen as it lands.
  late Set<String> _pending = _pendingOf(widget.brief);

  /// Decided items still in the section while they are consumed.
  final _consuming = <String>{};
  final _slide = ValueNotifier<_Slide?>(null);
  final _door = GlobalKey();

  static Set<String> _pendingOf(List<Json> brief) => {for (final b in brief) if (!_isDecided(b)) '${b['id']}'};

  @override
  void didUpdateWidget(_Proposals old) {
    super.didUpdateWidget(old);
    for (final b in widget.brief) {
      if (_isDecided(b) && _pending.contains('${b['id']}')) _consuming.add('${b['id']}');
    }
    _pending = _pendingOf(widget.brief);
  }

  @override
  void dispose() {
    _slide.dispose();
    super.dispose();
  }

  void _done(String id) {
    if (!mounted) return;
    if (_slide.value?.id == id) _slide.value = null;
    setState(() => _consuming.remove(id));
  }

  /// The swept item slides down into the door and fades, while the rows below
  /// rise by exactly its room and the section shrinks with them.
  void _consume(String id, BuildContext item) {
    final host = GlassState.hostOf(item), scene = host?.scene, shrink = scene?.shrinkBy;
    final box = item.findRenderObject(), door = _door.currentContext?.findRenderObject();
    if (host == null || shrink == null || box is! RenderBox || door is! RenderBox || !box.attached || !door.attached) return _done(id);
    if (host.body.sz || host.body.mode != 0) {
      // Wait for the section to come to rest.
      WidgetsBinding.instance
        ..addPostFrameCallback((_) => item.mounted ? _consume(id, item) : _done(id))
        ..scheduleFrame();
      return;
    }
    final d = box.size.height + G.rim, top = box.localToGlobal(Offset.zero).dy;
    final travel = door.localToGlobal(Offset.zero).dy - top - d;
    _slide.value = (id: id, d: d, travel: travel, p: 0);
    shrink(host, d, onP: (p) => _slide.value = (id: id, d: d, travel: travel, p: p), after: () => _done(id));
  }

  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    final brief = widget.brief;
    final shown = [for (final b in brief) if (!_isDecided(b) || _consuming.contains('${b['id']}')) b];
    final archived = brief.where((b) => _isDecided(b) && !_consuming.contains('${b['id']}')).length;
    final ids = [for (final b in shown) '${b['id']}'];
    Widget slid(int i, Widget child) => ValueListenableBuilder<_Slide?>(
          valueListenable: _slide,
          child: child,
          builder: (_, s, child) {
            if (s == null) return child!;
            final at = ids.indexOf(s.id);
            if (at < 0 || i < at) return child!;
            if (i == at) return Opacity(opacity: (1 - s.p).clamp(0.0, 1.0), child: Transform.translate(offset: Offset(0, s.travel * s.p), child: child));
            return Transform.translate(offset: Offset(0, -s.d * s.p), child: child);
          },
        );
    return Grow(
      id: 'set:h:proposals',
      title: S.proposals,
      badge: CountBadge(_pending.length),
      open: m.settingsOpen.contains('proposals'),
      onToggle: () => m.toggleSection('proposals'),
      children: () => [
        for (final (i, b) in shown.indexed)
          slid(i, _Proposal(b, key: ValueKey('set:p:${b['id']}'), onSwept: (c) => _consume('${b['id']}', c))),
        slid(shown.length, Door(key: _door, id: 'set:archive', nested: true, title: S.archive, count: archived, onTap: () => push(context, const ArchivePage()))),
      ],
    );
  }
}

/// A brief item: tag and status, the change, its replay. Selected, its circles
/// pop in: discuss, deny (the brief's skip) and approve (or deploy a ready
/// change), the last two signed.
class _Proposal extends StatefulWidget {
  const _Proposal(this.b, {super.key, required this.onSwept});
  final Json b;

  /// Its new colour has swept in: consume it.
  final void Function(BuildContext) onSwept;
  @override
  State<_Proposal> createState() => _ProposalState();
}

class _ProposalState extends State<_Proposal> with SingleTickerProviderStateMixin {
  /// Runs while a decided item's colour sweeps in; it is consumed when done.
  late final _sweep = AnimationController(vsync: this)..addStatusListener((s) => s == AnimationStatus.completed ? widget.onSwept(context) : null);

  @override
  void initState() {
    super.initState();
    if (_isDecided(widget.b)) WidgetsBinding.instance.addPostFrameCallback((_) => mounted ? _start() : null);
  }

  @override
  void didUpdateWidget(_Proposal old) {
    super.didUpdateWidget(old);
    if (_isDecided(widget.b) && !_isDecided(old.b)) _start();
  }

  void _start() => _sweep
    ..duration = M.t(context)
    ..forward(from: 0);

  @override
  void dispose() {
    _sweep.dispose();
    super.dispose();
  }

  Future<void> _act(String path, Json body) async {
    final m = AppModel.of(context);
    try {
      await signed(m.api, m.signer, path, body);
    } catch (_) {}
    m.refresh();
  }

  @override
  Widget build(BuildContext context) {
    final b = widget.b;
    final id = '${b['id']}';
    final decided = _isDecided(b);
    final (kind, word) = decided ? _decision(b) : (Kind.yellow, S.pending);
    final text = b['text'] as String? ?? '';
    final tag = _lanes[b['lane']] ?? '${b['lane'] ?? ''}';
    void discuss() => quoteAndGo(context, 'line', id, text, who: tag, tone: kind);
    final (verb, path) = b['state'] == 'ready' ? (S.deploy, '/v1/admin/deploy') : (S.approve, '/v1/admin/approve');
    return StatusItem(
      id: 'set:p:$id',
      nested: true,
      kind: kind,
      open: !decided,
      tag: tag,
      status: word,
      text: text,
      meta: '${b['replay'] ?? ''}'.isEmpty ? null : '${S.replay}${S.dot}${b['replay']}',
      selectable: !decided,
      actions: decided
          ? const []
          : [
              Disc(Glyph.reply, label: '${S.discuss}: $text', onTap: discuss),
              Disc(Glyph.x, label: '${S.deny}: $text', onTap: () => _act('/v1/admin/skip', {'item': id})),
              Disc(Glyph.check, label: '$verb: $text', onTap: () => _act(path, {'item': id})),
            ],
    );
  }
}

/// The archive: every decided proposal, approved (green) or denied (red), as
/// settled squares; selected, one can be discussed.
class ArchivePage extends StatelessWidget {
  const ArchivePage({super.key});
  @override
  Widget build(BuildContext context) => Frame(
        layer: 'archive',
        child: Loaded('/v1/week', builder: (c, w) {
          final decided = [for (final b in (w['brief'] as List? ?? const []).cast<Json>()) if (_isDecided(b)) b];
          return Pane(children: [
            PageHead(id: 'arch:head', title: S.archive, trailing: decided.isEmpty ? null : Lab('${decided.length}', color: K.half)),
            for (final b in decided)
              () {
                final (kind, word) = _decision(b);
                final text = b['text'] as String? ?? '';
                final tag = _lanes[b['lane']] ?? '${b['lane'] ?? ''}';
                // An approved change's hands-on link: its issue, or its mechanic's session.
                final link = '${b['link'] ?? ''}';
                return StatusItem(
                  key: ValueKey('arch:${b['id']}'),
                  id: 'arch:${b['id']}',
                  kind: kind,
                  open: false,
                  tag: tag,
                  status: word,
                  text: text,
                  meta: '${b['replay'] ?? ''}'.isEmpty ? null : '${S.replay}${S.dot}${b['replay']}',
                  selectable: true,
                  actions: [
                    Disc(Glyph.reply, label: '${S.discuss}: $text', onTap: () => quoteAndGo(c, 'line', '${b['id']}', text, who: tag, tone: kind)),
                    if (link.startsWith('https://')) Disc(Glyph.open, label: '${S.open}: $text', onTap: () => LinkService.view(link)),
                  ],
                );
              }(),
          ]);
        }),
      );
}

/// The model: endpoint and key (connect), then each role's model, changed by
/// cycling through what the connected endpoints list.
class _Model extends StatefulWidget {
  const _Model(this.card);

  /// The model card (API.md: GET /v1/setup): each role's model and the listing.
  final Json card;
  @override
  State<_Model> createState() => _ModelState();
}

class _ModelState extends State<_Model> {
  final _endpoint = TextEditingController(), _key = TextEditingController();
  String? _status;

  static const _roles = [('main', S.roleMain), ('sub', S.roleSub), ('stand_in', S.roleStandIn), ('fallback', S.roleFallback)];

  @override
  void dispose() {
    _endpoint.dispose();
    _key.dispose();
    super.dispose();
  }

  Future<void> _call(AppModel m, String path, Json body) async {
    try {
      await m.api.send('POST', path, json: body);
      if (mounted) setState(() => _status = null);
    } on ApiError catch (e) {
      if (mounted) setState(() => _status = '${S.refused} ${e.status}');
    } catch (_) {
      if (mounted) setState(() => _status = S.unreachable);
    }
    m.refresh();
  }

  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    final roles = widget.card['roles'] as Json? ?? const {};
    final models = (widget.card['models'] as List? ?? const []).cast<Json>();
    void cycle(String role) {
      final at = models.indexWhere((x) => x['id'] == roles[role]);
      final next = models[(at + 1) % models.length];
      _call(m, '/v1/setup/model/select', {'provider_id': next['provider_id'], 'model': next['id'], 'role': role});
    }

    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, spacing: G.rim, children: [
      Field(label: S.endpoint, placeholder: S.endpoint.toLowerCase(), controller: _endpoint, nested: true),
      Field(
        label: S.key,
        placeholder: S.key.toLowerCase(),
        controller: _key,
        obscure: true,
        nested: true,
        actions: [Disc(Glyph.check, label: '${S.connect} ${S.model.toLowerCase()}', onTap: () => _call(m, '/v1/setup/model', {'base_url': _endpoint.text.trim(), 'api_key': _key.text.trim()}))],
      ),
      if (_status != null) Padding(padding: const EdgeInsets.symmetric(horizontal: G.inner), child: Lab(_status!)),
      // Each role cycles through the listing; with nothing listed there is nothing to cycle.
      if (models.isNotEmpty)
        Padding(
          padding: const EdgeInsets.only(left: G.inner),
          child: Table(
            columnWidths: const {0: IntrinsicColumnWidth(), 1: FlexColumnWidth(), 2: IntrinsicColumnWidth()},
            defaultVerticalAlignment: TableCellVerticalAlignment.middle,
            children: [
              for (final (i, (role, name)) in _roles.indexed)
                TableRow(children: [
                  Padding(padding: const EdgeInsets.only(right: G.inner), child: Lab(name)),
                  Body('${roles[role] ?? S.none}'),
                  Padding(
                    padding: EdgeInsets.only(top: i == 0 ? 0 : G.rim, left: G.inner),
                    child: Disc(Glyph.cycle, label: '${S.change} ${name.toLowerCase()} ${S.model.toLowerCase()}', onTap: () => cycle(role)),
                  ),
                ]),
            ],
          ),
        ),
    ]);
  }
}

/// A setup form inside its section: a nested grow bubble of fields; the last
/// field carries the check that saves.
class _SetupForm extends StatefulWidget {
  const _SetupForm(this.id);
  final String id;
  @override
  State<_SetupForm> createState() => _SetupFormState();
}

class _SetupFormState extends State<_SetupForm> {
  late final (String, List<(String, String, bool)>) _form = _forms[widget.id]!;
  late final _c = {for (final f in _form.$2) f.$1: TextEditingController()};
  bool _open = false;
  Json? _res;
  String? _status;

  @override
  void dispose() {
    for (final c in _c.values) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _submit(AppModel m) async {
    final v = {for (final e in _c.entries) e.key: e.value.text.trim()};
    final body = widget.id == 'storage' ? {'bucket': v.values.every((x) => x.isEmpty) ? null : v} : v;
    try {
      final r = await m.api.send('POST', _form.$1, json: body);
      if (!mounted) return;
      setState(() {
        _res = r is Json ? r : null;
        _status = null;
      });
    } on ApiError catch (e) {
      if (mounted) setState(() => _status = '${S.refused} ${e.status}');
    } catch (_) {
      if (mounted) setState(() => _status = S.unreachable);
    }
    m.refresh();
  }

  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    final name = _names[widget.id] ?? widget.id;
    final fields = _form.$2;
    return Grow(
      title: name,
      open: _open,
      onToggle: () => setState(() => _open = !_open),
      children: () => [
        for (final (i, (key, label, secret)) in fields.indexed)
          Field(
            label: label,
            placeholder: label.toLowerCase(),
            controller: _c[key],
            obscure: secret,
            nested: true,
            actions: [if (i == fields.length - 1) Disc(Glyph.check, label: '${S.save} ${name.toLowerCase()}', onTap: () => _submit(m))],
          ),
        if (_status != null) Padding(padding: const EdgeInsets.symmetric(horizontal: G.inner), child: Lab(_status!)),
        if (_res?['key'] != null) KV([(S.backupKey, SelectableText('${_res!['key']}', style: T.lab()))]),
      ],
    );
  }
}

/// The door (PL-10, conventions: the Claude card): its status from the `door` card; not
/// open, a circle that opens it; open, its URL with copy and a circle that revokes it. Both
/// circles are signed with the device key, the act named in the signed body (AG-10). The
/// token the open answers is drawn here, with copy, until the owner leaves the card, and
/// kept nowhere else: not in the vault, the outbox, the model or any file, and never read
/// from the server again (G294).
class _Door extends StatefulWidget {
  const _Door(this.card);
  final Json card;
  @override
  State<_Door> createState() => _DoorState();
}

class _DoorState extends State<_Door> {
  /// What the open answered: the URL, and the token, which no one sees again.
  String? _url, _token;

  /// The last circle's refusal, or that the box was unreachable.
  String? _status;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    // The page left, or another pushed over it: the token goes.
    if (!Shown.of(context) || ModalRoute.of(context)?.isCurrent == false) _url = _token = null;
  }

  Future<void> _act(String door) async {
    final m = AppModel.of(context);
    try {
      final r = await signed(m.api, m.signer, '/v1/admin/door', {'door': door});
      if (!mounted) return;
      setState(() {
        _status = null;
        final answer = door == 'open' && r is Json ? r : const <String, dynamic>{};
        _url = answer['url'] as String?;
        _token = answer['token'] as String?;
      });
    } on ApiError catch (e) {
      if (mounted) setState(() => _status = '${S.refused} ${e.status}');
    } catch (_) {
      if (mounted) setState(() => _status = S.unreachable);
    }
    m.refresh();
  }

  /// A row of TEXT as written (its case carries meaning) and its copy circle (conventions:
  /// the stamp row doubles as the action row).
  Widget _copyRow(String text, String what) => Padding(
        padding: const EdgeInsets.only(left: G.inner),
        child: Row(spacing: G.inner, children: [
          Expanded(child: Body(text)),
          Disc(Glyph.check, label: '${S.copy}: $what', onTap: () => Clipboard.setData(ClipboardData(text: text))),
        ]),
      );

  @override
  Widget build(BuildContext context) {
    final url = _url ?? widget.card['url'] as String?;
    final open = url != null && url.isNotEmpty;
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, spacing: G.rim, children: [
      Row(spacing: G.inner, children: [
        Expanded(child: KV([(S.status, Lab('${widget.card['status'] ?? ''}'))])),
        open
            ? Disc(Glyph.x, label: '${S.revoke}: ${S.claude}', onTap: () => _act('close'))
            : Disc(Glyph.check, label: '${S.connect}: ${S.claude}', onTap: () => _act('open')),
      ]),
      if (open) _copyRow(url, S.url),
      if (_token case final token?) _copyRow(token, S.token.toLowerCase()),
      if (_status != null) Padding(padding: const EdgeInsets.symmetric(horizontal: G.inner), child: Lab(_status!)),
    ]);
  }
}

// --- Pairing -----------------------------------------------------------------------------

/// What pairing needs, available before there is a server to talk to.
class Pairing extends InheritedWidget {
  const Pairing({super.key, required this.vault, required this.signer, this.node, required super.child});
  final Vault vault;
  final Signer signer;

  /// The app's own tailnet node; null where the app holds none.
  final PhoneNode? node;
  static Pairing? of(BuildContext c) => c.dependOnInheritedWidgetOfExactType<Pairing>();
  @override
  bool updateShouldNotify(Pairing old) => false;
}

/// The pairing code: typed, or scanned from the server's screen.
class _PairField extends StatefulWidget {
  const _PairField({this.nested = false, this.onPaired});
  final bool nested;
  final void Function(bool)? onPaired;
  @override
  State<_PairField> createState() => _PairFieldState();
}

class _PairFieldState extends State<_PairField> {
  final _code = TextEditingController();
  String? _status;

  @override
  void dispose() {
    _code.dispose();
    super.dispose();
  }

  (Vault, Signer)? _keys(BuildContext context) {
    final p = Pairing.of(context);
    if (p != null) return (p.vault, p.signer);
    final m = AppModel.maybeOf(context);
    return m == null ? null : (m.vault, m.signer);
  }

  Future<void> _pair() async {
    final keys = _keys(context);
    final parsed = parsePair(_code.text);
    if (parsed == null || keys == null) return setState(() => _status = S.refused);
    try {
      await pair(keys.$1, keys.$2, parsed.$1, parsed.$2, node: Pairing.of(context)?.node);
      if (mounted) setState(() => _status = null);
      widget.onPaired?.call(true);
    } on ApiError catch (e) {
      if (mounted) setState(() => _status = '${S.refused} ${e.status}');
    } catch (_) {
      if (mounted) setState(() => _status = S.unreachable);
    }
  }

  @override
  Widget build(BuildContext context) => Column(crossAxisAlignment: CrossAxisAlignment.stretch, spacing: G.rim, children: [
        Field(
          label: S.code,
          placeholder: S.codePh,
          controller: _code,
          nested: widget.nested,
          onSubmitted: (_) => _pair(),
          actions: [
            Disc(Glyph.scan, label: S.scanCode, onTap: () async {
              final v = await push<String>(context, const _ScanPage());
              if (v != null) {
                _code.text = v;
                await _pair();
              }
            }),
            Disc(Glyph.check, label: '${S.pair} ${S.code.toLowerCase()}', onTap: _pair),
          ],
        ),
        if (_status != null) Padding(padding: EdgeInsets.symmetric(horizontal: widget.nested ? G.inner : G.inset), child: Lab(_status!)),
      ]);
}

/// The node's status word (conventions: the tailnet): a key past its expiry first, then
/// running, starting (or waiting on the tailnet's admin), and anything else not joined.
String tailnetWord(TailnetStatus s, DateTime now) => s.keyExpiry != null && !s.keyExpiry!.isAfter(now)
    ? S.keyExpired
    : switch (s.state) { 'Running' => S.joined, 'Starting' || 'NeedsMachineAuth' => S.joining, _ => S.notJoined };

/// The app's own tailnet node (PL-08 step 2): its status, its key's expiry while it has
/// one, and, until it is joined, the control server and the circle that joins.
class _Tailnet extends StatefulWidget {
  const _Tailnet({this.nested = false});
  final bool nested;
  @override
  State<_Tailnet> createState() => _TailnetState();
}

class _TailnetState extends State<_Tailnet> {
  final _control = TextEditingController();
  StreamSubscription<TailnetStatus>? _sub;
  TailnetStatus? _s;
  PhoneNode? _node;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final node = Pairing.of(context)?.node;
    if (identical(node, _node)) return;
    _node = node;
    _sub?.cancel();
    _sub = node?.changes().listen((s) => mounted ? setState(() => _s = s) : null);
    node?.vault.read('control').then((c) => c != null && _control.text.isEmpty ? _control.text = c : null);
  }

  @override
  void dispose() {
    _sub?.cancel();
    _control.dispose();
    super.dispose();
  }

  void _join() => unawaited(_node?.join(_control.text.trim()));

  @override
  Widget build(BuildContext context) {
    final s = _s;
    final word = s == null ? S.notJoined : tailnetWord(s, DateTime.now());
    final exp = s?.keyExpiry?.toLocal();
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, spacing: G.rim, children: [
      KV(inset: widget.nested ? G.inner : G.inset, [
        (S.tailnet, Lab(word)),
        if (exp != null) (S.phoneKeyExpires, Stamp(longDate(exp))),
      ]),
      if (word != S.joined && word != S.joining)
        Field(
          label: S.control,
          placeholder: S.controlPh,
          controller: _control,
          nested: widget.nested,
          onSubmitted: (_) => _join(),
          actions: [Disc(Glyph.check, label: '${S.join}: ${S.tailnet.toLowerCase()}', onTap: _join)],
        ),
    ]);
  }
}

/// First run: an unpaired phone shows its tailnet node and the pairing code.
class PairPage extends StatelessWidget {
  const PairPage({super.key, required this.onPaired});
  final void Function(bool) onPaired;
  @override
  Widget build(BuildContext context) => Frame(
        layer: 'pair',
        child: Pane(children: [
          PageHead(title: S.pair),
          if (Pairing.of(context)?.node?.node != null) const _Tailnet(),
          _PairField(onPaired: onPaired),
        ]),
      );
}

class _ScanPage extends StatelessWidget {
  const _ScanPage();
  @override
  Widget build(BuildContext context) {
    var done = false;
    return Frame(
      layer: 'scan',
      child: MobileScanner(onDetect: (cap) {
        final v = cap.barcodes.isEmpty ? null : cap.barcodes.first.rawValue;
        if (v != null && !done && parsePair(v) != null) {
          done = true;
          Navigator.of(context).pop(v);
        }
      }),
    );
  }
}
