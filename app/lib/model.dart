// What the screens share: the thread as the event stream delivers it, the
// composer and its quote, the Omi chip, presence, and a revision that makes
// every loaded projection refetch when something lands.
import 'dart:async';

import 'package:flutter/foundation.dart' show mapEquals;
import 'package:flutter/widgets.dart';

import 'api.dart';
import 'device/transport.dart';
import 'link.dart';
import 'services.dart';
import 'strings.dart';

class Quote {
  const Quote(this.kind, this.id, this.text, {this.who = '', this.when = '', this.tone = 'clear'});
  final String kind; // heard | draft | question | tap | line
  final String id, text;

  /// Drawn in the composer and on the sent message: who said it, when, and its
  /// source's colour (a box kind's name: clear, orange, blue, green, yellow, red).
  final String who, when, tone;

  /// As the message carries it (API.md: Quote): what it answers, as the owner saw it.
  Json get json => {
        'kind': kind,
        'id': id,
        if (who.isNotEmpty) 'who': who,
        if (when.isNotEmpty) 'when': when,
        if (text.isNotEmpty) 'text': text,
        if (tone.isNotEmpty) 'tone': tone,
      };

  static Quote? from(Object? j) => j is Json && j['kind'] is String && j['id'] != null
      ? Quote(j['kind'] as String, '${j['id']}', '${j['text'] ?? ''}', who: '${j['who'] ?? ''}', when: '${j['when'] ?? ''}', tone: '${j['tone'] ?? 'clear'}')
      : null;
}

/// Pairs and reconnects the Omi; the simulator stands in for the radio when
/// the build sets OMI_SIM.
class OmiPairing {
  OmiPairing(this.link, this.vault,
      {this.sim, Stream<(String, String)> Function()? scan, DeviceTransport Function(String id)? radio, Future<void> Function()? stopScan})
      : scan = scan ?? (() => BleTransport.scan().map((d) => (d.deviceId, d.name ?? d.deviceId))),
        radio = radio ?? BleTransport.new,
        stopScan = stopScan ?? BleTransport.stopScan;
  final Link link;
  final Vault vault;
  final Uri? sim;
  final Stream<(String, String)> Function() scan;
  final DeviceTransport Function(String id) radio;
  final Future<void> Function() stopScan;

  Future<void> resume() async {
    final id = await vault.read('omi');
    if (sim != null) return attachSim();
    if (id != null) await _attach(radio(id));
  }

  Future<void> attachSim() => _attach(SimTransport(sim!));

  Future<void> choose(String id) async {
    await stopScan().catchError((_) {});
    await vault.write('omi', id);
    await LinkService.unrestricted();
    await _attach(radio(id));
  }

  /// Out of range, the link keeps asking until the Omi is back; the page
  /// shows its state from the server's omi state.
  Future<void> _attach(DeviceTransport t) => link.attachOmi(t);
}

class AppModel extends ChangeNotifier {
  AppModel({required this.api, required this.link, required this.signer, required this.omi, required this.player, required this.vault});
  final Api api;
  final Link link;
  final Signer signer;
  final OmiPairing omi;
  final Player player;
  final Vault vault;

  final composer = TextEditingController();
  final composerFocus = FocusNode();

  /// Journal's search, shared by days and taps as the owner types it.
  final search = TextEditingController();
  Quote? quote;
  final thread = <Json>[];
  final _awaiting = <Json>[];
  final freshTaps = <String>{};
  Json? omiState;
  bool working = false;
  int revision = 0;

  /// The top-level pages, in the nav pill's order; [tab] is one of them.
  static const chatPage = 0, journalPage = 1, tasksPage = 2, omiPage = 3, settingsPage = 4;

  /// The top-level page on view.
  int tab = chatPage;
  bool navOpen = false;

  /// The journal's last tab: days or taps.
  bool journalTaps = false;

  /// The settings sections left open.
  final settingsOpen = <String>{};

  /// The taps left open, by their identity on their page (`taps:<id>` in
  /// Journal); a search result opens its tap.
  final tapsOpen = <String>{};

  /// The blob the player is playing, so one stretch plays at a time.
  String? playing;
  String? focus;
  final _subs = <StreamSubscription>[];

  static AppModel of(BuildContext c) => maybeOf(c)!;
  static AppModel? maybeOf(BuildContext c) => c.dependOnInheritedWidgetOfExactType<Scope>()?.notifier;

  Future<void> load() async {
    _subs
      ..add(link.events.listen(on))
      ..add(link.changed.listen((_) => notifyListeners()))
      ..add(link.sent.stream.listen((s) {
        // An answer after the stream's echo (or a retry's, which the server echoes
        // no more) waits on nothing.
        final b = s.$1['body'];
        if (s.$1['path'] == '/v1/messages' && !_echoed.contains('${(b as Json)['client_msg_id']}')) _awaiting.add({...b, 'id': (s.$2 as Json?)?['id']});
      }));
    try {
      final ev = ((await api.get('/v1/thread'))['events'] as List).cast<Json>();
      for (final e in ev) {
        _upsert(e);
      }
    } catch (_) {}
    notifyListeners();
  }

  @override
  void dispose() {
    for (final s in _subs) {
      s.cancel();
    }
    composer.dispose();
    composerFocus.dispose();
    search.dispose();
    super.dispose();
  }

  /// One item per draft and per question, whatever event last updated it.
  static String? mergeKey(Json e) => switch (e['type']) {
        'draft' => 'd:${e['draft_id']}',
        'question' => 'q:${e['question_id']}',
        _ => null,
      };

  void _upsert(Json e) {
    if (thread.any((x) => x['id'] == e['id'])) return;
    final k = mergeKey(e);
    final i = k == null ? -1 : thread.indexWhere((x) => mergeKey(x) == k);
    // An update carries what changed; what it leaves out stays as it was.
    i >= 0 ? thread[i] = {...thread[i], ...e} : thread.add(e);
  }

  /// One event from the server's stream.
  void on(Json e) {
    switch (e['type']) {
      case 'message' || 'draft' || 'question' || 'step':
        _upsert(e);
        if (e['type'] == 'message' && e['from'] == 'owner') {
          _awaiting.removeWhere((a) => a['client_msg_id'] == e['client_msg_id']);
        }
      case 'tap':
        freshTaps.add(e['at'] as String);
      case 'omi':
        // The link puts the server's answer to each report here (one every 5 s while linked,
        // transport.c BATTERY_REFRESH_INTERVAL_CONNECTED); one that differs only in its time and
        // id changes nothing drawn, so nothing is refetched.
        if (mapEquals(_omiSame(omiState), _omiSame(e))) return;
        omiState = e;
      case 'presence':
        working = e['working'] == true;
    }
    revision++;
    notifyListeners();
  }

  static Json? _omiSame(Json? e) => e == null ? null : ({...e}..remove('at')..remove('id'));

  /// The client message ids of the owner's messages the stream has echoed.
  Set<String> get _echoed => {
        for (final e in thread)
          if (e['type'] == 'message' && e['from'] == 'owner' && e['client_msg_id'] != null) '${e['client_msg_id']}',
      };

  /// Owner messages sent or queued, less those the stream has echoed, whatever
  /// order the echo and the answer came in: (client message id, text, quote, status).
  List<(String, String, Quote?, String?)> get pending {
    final echoed = _echoed;
    return [
      for (final (b, w) in [
        for (final a in _awaiting) (a, null),
        for (final (e, w) in [for (final e in link.outbox.items) (e, S.queued), for (final e in link.outbox.refused) (e, S.refused)])
          if (e['path'] == '/v1/messages') (e['body'] as Json, w),
      ])
        if (!echoed.contains('${b['client_msg_id']}')) ('${b['client_msg_id']}', b['text'] as String, Quote.from(b['quote']), w),
    ];
  }

  /// Discussing an item quotes it into the composer in chat; the owner
  /// answers in their own words.
  void quoteItem(String kind, String id, String text, {String who = '', String when = '', String tone = 'clear'}) {
    quote = Quote(kind, id, text, who: who, when: when, tone: tone);
    tab = chatPage;
    notifyListeners();
    composerFocus.requestFocus();
  }

  void toggleNav() {
    navOpen = !navOpen;
    notifyListeners();
  }

  void play(String? blob) {
    playing = blob;
    notifyListeners();
  }

  void toggleSection(String id) {
    settingsOpen.contains(id) ? settingsOpen.remove(id) : settingsOpen.add(id);
    notifyListeners();
  }

  void showJournal({required bool taps}) {
    journalTaps = taps;
    notifyListeners();
  }

  void toggleTap(String id) {
    tapsOpen.contains(id) ? tapsOpen.remove(id) : tapsOpen.add(id);
    notifyListeners();
  }

  /// Journal's taps with [id] open (a search result for a tap).
  void openTap(String id) {
    tab = journalPage;
    journalTaps = true;
    tapsOpen.add('taps:$id');
    notifyListeners();
  }

  /// Refetch every loaded projection (after an action of the owner's).
  void refresh() {
    revision++;
    notifyListeners();
  }

  void setTab(int i) {
    tab = i;
    notifyListeners();
  }

  void clearQuote() {
    quote = null;
    notifyListeners();
  }

  /// Sends what the owner typed; returns its client message id (null: nothing typed).
  String? send() {
    final text = composer.text.trim();
    if (text.isEmpty) return null;
    final q = quote;
    composer.clear();
    quote = null;
    notifyListeners();
    return link.outbox.message(text, q?.json);
  }

  /// Long-press on any line: a tap at that line's time.
  Future<void> makeTap(String at, Json? line) =>
      link.outbox.add('POST', '/v1/taps', {'at': at, 'how': 'app', 'line': line});

  /// A notification was tapped: the Omi page for the Omi's battery, chat at the
  /// message otherwise.
  void opened(String payload) => payload == PhoneNotifier.omi ? setTab(omiPage) : openAt(payload);

  /// A notification was tapped: chat, at that message.
  void openAt(String eventId) {
    tab = chatPage;
    focus = eventId;
    notifyListeners();
  }
}

/// The model to every page; none before the phone is paired.
class Scope extends InheritedNotifier<AppModel> {
  const Scope({super.key, required AppModel? model, required super.child}) : super(notifier: model);
}
