// Omi (the pendant's state and pairing), Settings (proposals, model, pair,
// feeds, system, spend), first-run pairing, and the browser live view.
import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:material_ui/material_ui.dart';
import 'package:mobile_scanner/mobile_scanner.dart';

import '../api.dart';
import '../model.dart';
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
    final state = switch (o['state']) { 'live' => S.live, 'syncing' => S.syncing, 'out_of_range' => S.outOfRange, _ => '' };
    final connected = const {'live', 'syncing'}.contains(o['state']);
    final battery = o['battery'] as num?;
    final waiting = (o['waiting_files'] as num? ?? 0).toInt();
    final found = m.omi.sim != null ? {m.omi.sim.toString(): S.omi} : _found;
    return Pane(children: [
      PageHead(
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
    ]);
  }
}

// --- Settings ---------------------------------------------------------------------------

const _lanes = {'breakage': S.breakage, 'security': S.security, 'ideas': S.idea, 'standing': S.standing};
const _decided = {'approved', 'granted', 'deployed', 'denied'};

/// The fields each setup form posts and the endpoint it posts to.
const _forms = <String, (String, List<(String, String, bool)>)>{
  'mail': ('/v1/setup/mail', [('imap', S.imap, false), ('smtp', S.smtp, false), ('user', S.user, false), ('password', S.password, true)]),
  'calendar': ('/v1/setup/calendar', [('url', S.url, true)]),
  'storage': ('/v1/setup/storage', [('endpoint', S.endpoint, false), ('bucket', S.bucket, false), ('key', S.key, false), ('secret', S.secret, true), ('region', S.region, false)]),
  'backups': ('/v1/setup/backups', [('second_disk', S.secondDisk, false), ('offsite', S.offsite, false)]),
  'updates': ('/v1/setup/updates', [('github_token', S.githubToken, true), ('mechanic', S.mechanic, false)]),
};

const _names = {
  'mail': S.mail, 'calendar': S.calendar, 'texts': S.texts, 'storage': S.storage, 'backups': S.backups, 'updates': S.updates,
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

class SettingsPane extends StatelessWidget {
  const SettingsPane({super.key});

  @override
  Widget build(BuildContext context) => Loaded('/v1/week', builder: (c, w) {
        final m = AppModel.of(c);
        Widget section(String id, String title, List<Widget> Function() children, {Widget? badge}) =>
            Grow(title: title, badge: badge, open: m.settingsOpen.contains(id), onToggle: () => m.toggleSection(id), children: children);
        final brief = (w['brief'] as List? ?? const []).cast<Json>();
        final health = (w['health'] as Json?) ?? const {};
        final spend = (w['spend'] as List? ?? const []).cast<Json>();
        final pending = brief.where((b) => !_decided.contains(b['state'])).length;
        return Loaded('/v1/setup', builder: (c, s) {
          final cards = {for (final card in (s['cards'] as List? ?? const []).cast<Json>()) card['id'] as String: card};
          String status(String id) => '${cards[id]?['status'] ?? ''}';
          return Pane(children: [
            section('proposals', S.proposals, badge: CountBadge(pending), () => [for (final b in brief) _Proposal(b)]),
            section('model', S.model, () => [KV([(S.model, Val(status('model')))]), const _Model()]),
            section('pair', S.pair, () => [KV([(S.paired, Lab(status('pair')))]), const _PairField(nested: true)]),
            section('feeds', S.feeds, () => [
                  KV([
                    for (final id in const ['mail', 'calendar', 'texts'])
                      (_names[id]!, () {
                        final (words, t) = splitTime(status(id));
                        return Val(words, stamp: t);
                      }()),
                  ]),
                  for (final id in const ['mail', 'calendar']) _SetupForm(id),
                  const _Texts(),
                ]),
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
                  (S.updates, Lab(status('updates'))),
                  if (model != null)
                    (
                      S.model,
                      '${model['last_failure'] ?? ''}'.isNotEmpty
                          ? Val(S.failed, stamp: splitTime(model['last_failure']).$2)
                          : Val(S.answered, stamp: splitTime(model['last_answer']).$2)
                    ),
                ]),
                for (final id in const ['storage', 'backups', 'updates']) _SetupForm(id),
              ];
            }),
            section('spend', S.spend, () {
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

/// A brief item: tag and status, the change, its replay; discuss, and the one
/// signed decision its state allows (approve, grant, deploy).
class _Proposal extends StatelessWidget {
  const _Proposal(this.b);
  final Json b;

  Future<void> _act(BuildContext context, String path, Json body) async {
    final m = AppModel.of(context);
    try {
      await signed(m.api, m.signer, path, body);
    } catch (_) {}
    m.refresh();
  }

  @override
  Widget build(BuildContext context) {
    final state = '${b['state'] ?? ''}';
    final decided = _decided.contains(state);
    final kind = state == 'denied' ? Kind.red : (decided ? Kind.green : Kind.yellow);
    final word = state == 'denied' ? S.denied : (decided ? S.approved : S.pending);
    final text = b['text'] as String? ?? '';
    final tag = _lanes[b['lane']] ?? '${b['lane'] ?? ''}';
    void discuss() => quoteAndGo(context, 'line', '${b['id']}', text, who: tag, tone: kind);
    final decision = switch ((b['lane'], state)) {
      (_, _) when decided => null,
      (_, 'ready') => Disc(Glyph.check, label: '${S.deploy}: $text', onTap: () => _act(context, '/v1/admin/deploy', {'candidate': b['id']})),
      ('standing', _) => Disc(Glyph.check, label: '${S.grant}: $text', onTap: () => _act(context, '/v1/admin/grant', {'step': b['id']})),
      _ => Disc(Glyph.check, label: '${S.approve}: $text', onTap: () => _act(context, '/v1/admin/approve', {'item': b['id']})),
    };
    return StatusItem(
      kind: kind,
      open: !decided,
      tag: tag,
      status: word,
      text: text,
      meta: '${b['replay'] ?? ''}'.isEmpty ? null : '${S.replay}${S.dot}${b['replay']}',
      onTap: discuss,
      actions: [Disc(Glyph.reply, label: '${S.discuss}: $text', onTap: discuss), ?decision],
    );
  }
}

/// The model: endpoint and key (connect), then each role's model, changed by
/// cycling through what the endpoint lists.
class _Model extends StatefulWidget {
  const _Model();
  @override
  State<_Model> createState() => _ModelState();
}

class _ModelState extends State<_Model> {
  final _endpoint = TextEditingController(), _key = TextEditingController();
  Json? _res;
  String? _status;
  final _chosen = <String, int>{};

  static const _roles = [('main', S.roleMain), ('sub', S.roleSub), ('stand_in', S.roleStandIn), ('fallback', S.roleFallback)];

  @override
  void dispose() {
    _endpoint.dispose();
    _key.dispose();
    super.dispose();
  }

  Future<void> _connect(AppModel m) async {
    try {
      final r = await m.api.send('POST', '/v1/setup/model', json: {'base_url': _endpoint.text.trim(), 'api_key': _key.text.trim()});
      if (!mounted) return;
      setState(() {
        _res = r is Json ? r : null;
        _chosen.clear(); // a new listing: picks from the last one mean nothing here
        _status = null;
      });
    } on ApiError catch (e) {
      if (mounted) setState(() => _status = '${S.refused} ${e.status}');
    } catch (_) {
      if (mounted) setState(() => _status = S.unreachable);
    }
    m.refresh();
  }

  Future<void> _cycle(AppModel m, String role, List<Json> models) async {
    final next = ((_chosen[role] ?? -1) + 1) % models.length;
    try {
      await m.api.send('POST', '/v1/setup/model/select', json: {'provider_id': _res?['provider_id'], 'model': models[next]['id'], 'role': role});
      if (!mounted) return;
      setState(() {
        _chosen[role] = next;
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
    final models = (_res?['models'] as List? ?? const []).cast<Json>();
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, spacing: G.rim, children: [
      Field(label: S.endpoint, placeholder: S.endpoint.toLowerCase(), controller: _endpoint, nested: true),
      Field(
        label: S.key,
        placeholder: S.key.toLowerCase(),
        controller: _key,
        obscure: true,
        nested: true,
        actions: [Disc(Glyph.check, label: '${S.connect} ${S.model.toLowerCase()}', onTap: () => _connect(m))],
      ),
      if (_status != null) Padding(padding: const EdgeInsets.symmetric(horizontal: G.inner), child: Lab(_status!)),
      if (models.isNotEmpty) ...[
        Padding(padding: const EdgeInsets.symmetric(horizontal: G.inner), child: Lab('${_res?['format'] ?? ''}', color: K.half)),
        Padding(
          padding: const EdgeInsets.only(left: G.inner),
          child: Table(
            columnWidths: const {0: IntrinsicColumnWidth(), 1: FlexColumnWidth(), 2: IntrinsicColumnWidth()},
            defaultVerticalAlignment: TableCellVerticalAlignment.middle,
            children: [
              for (final (role, name) in _roles)
                TableRow(children: [
                  Padding(padding: const EdgeInsets.only(right: G.inner), child: Lab(name)),
                  Body(_chosen[role] == null || _chosen[role]! >= models.length ? S.none : '${models[_chosen[role]!]['id']}'),
                  Padding(
                    padding: const EdgeInsets.only(top: G.rim),
                    child: Disc(Glyph.cycle, label: '${S.change} ${name.toLowerCase()} ${S.model.toLowerCase()}', onTap: () => _cycle(m, role, models)),
                  ),
                ]),
            ],
          ),
        ),
      ],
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

/// Texts: connecting answers with the emoji the phone will see.
class _Texts extends StatefulWidget {
  const _Texts();
  @override
  State<_Texts> createState() => _TextsState();
}

class _TextsState extends State<_Texts> {
  String? _got;
  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    return Glass(
      kind: Kind.green,
      open: true,
      padding: const EdgeInsets.fromLTRB(G.inner, G.rim, G.rim, G.rim),
      child: Row(spacing: G.inner, children: [
        Expanded(child: Wrap(spacing: G.rim, crossAxisAlignment: WrapCrossAlignment.center, children: [Lab(S.texts), if (_got != null) Lab(_got!)])),
        Disc(Glyph.check, label: '${S.connect} ${S.texts.toLowerCase()}', onTap: () async {
          try {
            final r = await m.api.send('POST', '/v1/setup/texts', json: <String, dynamic>{}) as Json?;
            if (mounted) setState(() => _got = '${S.emoji} ${r?['emoji'] ?? ''}');
          } catch (_) {
            if (mounted) setState(() => _got = S.unreachable);
          }
          m.refresh();
        }),
      ]),
    );
  }
}

// --- Pairing -----------------------------------------------------------------------------

/// What pairing needs, available before there is a server to talk to.
class Pairing extends InheritedWidget {
  const Pairing({super.key, required this.vault, required this.signer, required super.child});
  final Vault vault;
  final Signer signer;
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
      await pair(keys.$1, keys.$2, parsed.$1, parsed.$2);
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

/// First run: an unpaired phone shows only the pairing code.
class PairPage extends StatelessWidget {
  const PairPage({super.key, required this.onPaired});
  final void Function(bool) onPaired;
  @override
  Widget build(BuildContext context) => Frame(
        child: Pane(children: [PageHead(title: S.pair), _PairField(onPaired: onPaired)]),
      );
}

class _ScanPage extends StatelessWidget {
  const _ScanPage();
  @override
  Widget build(BuildContext context) {
    var done = false;
    return Frame(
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

// --- Browser ---------------------------------------------------------------------------------

/// The agent's browser, live: JPEG frames in; taps and keys out while the
/// owner holds the wheel. Nothing typed is shown or kept.
class BrowserPage extends StatefulWidget {
  const BrowserPage({super.key});
  @override
  State<BrowserPage> createState() => _BrowserPageState();
}

class _BrowserPageState extends State<BrowserPage> {
  Sock? _sock;
  Uint8List? _frame;
  Size? _size;
  bool _held = false;
  final _keys = TextEditingController();

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (_sock != null) return;
    final s = _sock = AppModel.of(context).api.socket('/v1/browser/live');
    s.messages.listen((f) {
      if (f is List<int> && mounted) {
        final b = Uint8List.fromList(f);
        setState(() {
          _frame = b;
          _size = jpegSize(b) ?? _size;
        });
      }
    }, onError: (_) {});
  }

  @override
  void dispose() {
    if (_held) _send({'type': 'give'});
    _sock?.close();
    _keys.dispose();
    super.dispose();
  }

  void _send(Json m) => _sock?.add(jsonEncode(m));

  void _mouse(Offset local, Size box, String event) {
    final s = _size;
    if (!_held || s == null) return;
    _send({'type': 'mouse', 'x': (local.dx / box.width * s.width).round(), 'y': (local.dy / box.height * s.height).round(), 'event': event});
  }

  @override
  Widget build(BuildContext context) {
    final f = _frame, s = _size;
    final pad = MediaQuery.paddingOf(context);
    return Frame(
      child: Padding(
        padding: EdgeInsets.fromLTRB(G.margin, G.top + pad.top, G.margin, G.margin + pad.bottom),
        child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, spacing: look.gap, children: [
          const PageHead(title: S.browser),
          Expanded(
            child: Center(
              child: f == null || s == null
                  ? const SizedBox.shrink()
                  : AspectRatio(
                      aspectRatio: s.width / s.height,
                      child: LayoutBuilder(
                        builder: (_, box) => Semantics(
                          label: S.browser,
                          image: true,
                          child: Listener(
                            onPointerDown: (e) => _mouse(e.localPosition, box.biggest, 'down'),
                            onPointerMove: (e) => _mouse(e.localPosition, box.biggest, 'move'),
                            onPointerUp: (e) => _mouse(e.localPosition, box.biggest, 'up'),
                            child: Image.memory(f, gaplessPlayback: true, fit: BoxFit.fill),
                          ),
                        ),
                      ),
                    ),
            ),
          ),
          Row(spacing: G.rim, children: [
            Flexible(
              child: Toggle(
              state: '${S.wheel}${S.dot}${_held ? S.you : S.plebian}',
              swapLabel: '${_held ? S.give : S.take}: ${S.wheel.toLowerCase()}',
              onSwap: () {
                setState(() => _held = !_held);
                _send({'type': _held ? 'take' : 'give'});
              },
              ),
            ),
            if (_held)
              Expanded(
              child: Field(
                label: S.keys,
                placeholder: S.keysPh,
                controller: _keys,
                obscure: true,
                onChanged: (v) {
                  if (v.isNotEmpty) _send({'type': 'key', 'text': v});
                  _keys.clear();
                },
                onSubmitted: (_) => _send({'type': 'key', 'key': 'Enter'}),
                actions: [Disc(Glyph.x, label: '${S.backspace}: ${S.keys.toLowerCase()}', onTap: () => _send({'type': 'key', 'key': 'Backspace'}))],
              ),
            ),
          ]),
        ]),
      ),
    );
  }
}

/// Width and height from a JPEG's start-of-frame marker (ITU T.81, B.2.2).
Size? jpegSize(Uint8List b) {
  var i = 2;
  while (i + 9 < b.length) {
    if (b[i] != 0xFF) return null;
    final marker = b[i + 1], len = (b[i + 2] << 8) | b[i + 3];
    if (marker >= 0xC0 && marker <= 0xCF && marker != 0xC4 && marker != 0xC8 && marker != 0xCC) {
      return Size(((b[i + 7] << 8) | b[i + 8]).toDouble(), ((b[i + 5] << 8) | b[i + 6]).toDouble());
    }
    i += 2 + len;
  }
  return null;
}
