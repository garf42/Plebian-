// The phone's two links, held by the background service with the app closed:
// the server link (event stream, outbox, live audio, offline files) and the
// Omi link (through OmiDevice). Nothing here depends on a screen.
import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';
import 'dart:typed_data';

import 'api.dart';
import 'device/omi_device.dart';
import 'device/omi_protocol.dart';
import 'device/smp.dart';
import 'device/transport.dart';

/// Retry delays after RFC 6298 (TCP retransmission): start at 1 s, double,
/// cap at 60 s (the smallest maximum the RFC allows).
class Backoff {
  Duration _d = const Duration(seconds: 1);
  Duration next() {
    final d = _d;
    _d = Duration(seconds: min(_d.inSeconds * 2, 60));
    return d;
  }

  void reset() => _d = const Duration(seconds: 1);
}

/// Raises the phone's notifications: a message the agent started, and the Omi's
/// battery dropping below the line.
abstract class Notifier {
  Future<void> show(Json event);
  Future<void> battery(int level);
}

/// Omi's app notifies once each time the Omi's battery drops below 20%, and again only
/// after a level above it (omi@2fd0a9d app/lib/providers/device_provider.dart
/// initiateBleBatteryListener).
const batteryLow = 20;

String _rand() => List.generate(16, (_) => Random.secure().nextInt(256).toRadixString(16).padLeft(2, '0')).join();

/// Owner messages, taps and notes, persisted in order and sent in order
/// whenever the server answers.
class Outbox {
  Outbox(this.file, this.api, {this.onChange, this.onSent}) {
    if (file.existsSync()) {
      for (final l in file.readAsLinesSync()) {
        if (l.isNotEmpty) items.add(jsonDecode(l) as Json);
      }
    }
  }
  final File file;
  final Api api;
  final void Function()? onChange;
  final void Function(Json item, dynamic response)? onSent;
  final items = <Json>[];
  final refused = <Json>[];
  final _backoff = Backoff();
  bool _running = false;
  Timer? _retry;

  void _save() => file.writeAsStringSync(items.map((e) => '${jsonEncode(e)}\n').join());

  Future<void> add(String method, String path, Json body) async {
    items.add({'method': method, 'path': path, 'body': body});
    _save();
    onChange?.call();
    unawaited(drain());
  }

  /// Sends a message typed by the owner. [quote] is what they tapped, if
  /// anything. Returns its client message id.
  String message(String text, Json? quote) {
    final id = _rand();
    unawaited(add('POST', '/v1/messages', {
      'client_msg_id': id,
      'text': text,
      'sent_at': DateTime.now().toUtc().toIso8601String(),
      'quote': quote,
    }));
    return id;
  }

  Future<void> drain() async {
    if (_running) return;
    _running = true;
    _retry?.cancel();
    try {
      while (items.isNotEmpty) {
        final e = items.first;
        try {
          final res = await api.send(e['method'] as String, e['path'] as String, json: e['body']);
          onSent?.call(e, res);
        } on ApiError catch (err) {
          final s = err.status;
          if (s == 401 || s == 408 || s == 429 || s >= 500) return _later();
          refused.add(e); // refused for good: kept visible, never silent
        } catch (_) {
          return _later();
        }
        items.removeAt(0);
        _save();
        _backoff.reset();
        onChange?.call();
      }
    } finally {
      _running = false;
    }
  }

  void _later() {
    _retry?.cancel();
    _retry = Timer(_backoff.next(), drain);
  }
}

/// Live Omi audio to /v1/audio/live: each frame is spooled to disk first and
/// sent from the spool in order, so frames heard while the server is
/// unreachable go out, in order, when it returns.
class AudioUplink {
  AudioUplink(this.api, this.spool);
  final Api api;
  final File spool;
  int codec = codecOpus, offsetMs = 0;
  int _read = 0;
  Sock? _sock;
  bool _running = false;
  final _backoff = Backoff();
  Timer? _retry;

  /// The wire frame: u16 LE packet number, i64 LE arrival unix ms, payload.
  static Uint8List wire(AudioFrame f) {
    final b = BytesBuilder()
      ..add((ByteData(10)
            ..setUint16(0, f.packet, Endian.little)
            ..setInt64(2, f.arrivalMs, Endian.little))
          .buffer
          .asUint8List())
      ..add(f.bytes);
    return b.takeBytes();
  }

  void add(AudioFrame f) {
    final w = wire(f);
    spool.writeAsBytesSync([...u32le(w.length), ...w], mode: FileMode.append, flush: true);
    unawaited(drain());
  }

  /// Opens a new socket for a new device session (codec or clock may differ).
  void restart() {
    _sock?.close();
    _sock = null;
  }

  Future<void> drain() async {
    if (_running) return;
    _running = true;
    try {
      while (true) {
        final data = spool.existsSync() ? spool.readAsBytesSync() : Uint8List(0);
        if (_read >= data.length) {
          if (_read > 0) spool.writeAsBytesSync(const [], flush: true);
          _read = 0;
          return;
        }
        final sock = _sock ??= _open();
        while (_read + 4 <= data.length) {
          final n = readU32le(data.sublist(_read, _read + 4));
          sock.add(Uint8List.sublistView(data, _read + 4, _read + 4 + n));
          _read += 4 + n;
        }
        await Future<void>.delayed(Duration.zero);
      }
    } catch (_) {
      // shortcut: the API has no per-frame ack, so frames already handed to a
      // socket that then fails are counted as sent; upgrade when it acks.
      _sock = null;
      _retry?.cancel();
      _retry = Timer(_backoff.next(), drain);
    } finally {
      _running = false;
    }
  }

  Sock _open() {
    final s = api.socket('/v1/audio/live', {'codec': '$codec', 'offset_ms': '$offsetMs'});
    s.messages.listen((_) => _backoff.reset(), onError: (_) => _sock = null, onDone: () {
      if (identical(_sock, s)) _sock = null;
    }, cancelOnError: true);
    return s;
  }
}

/// The server link and the Omi link together.
class Link {
  Link({required this.api, required this.dir, required this.notifier}) {
    outbox = Outbox(File('${dir.path}/outbox.jsonl'), api, onChange: () => _changed.add(null), onSent: (e, r) => sent.add((e, r)));
    uplink = AudioUplink(api, File('${dir.path}/audio.spool'));
    final last = File('${dir.path}/events.last');
    lastId = last.existsSync() ? last.readAsStringSync() : null;
  }
  final Api api;
  final Directory dir;
  final Notifier notifier;
  late final Outbox outbox;
  late final AudioUplink uplink;
  String? lastId;

  final _events = StreamController<Json>.broadcast();
  final _changed = StreamController<void>.broadcast();
  final sent = StreamController<(Json, dynamic)>.broadcast();
  Stream<Json> get events => _events.stream;
  Stream<void> get changed => _changed.stream;

  bool reachable = false;
  bool _closed = false;
  Sock? _sock;

  // Omi state, as posted to /v1/omi/state.
  OmiDevice? omi;
  bool omiConnected = false;
  int waitingFiles = 0;

  Future<void> start() async {
    if (lastId == null) {
      try {
        final ev = ((await api.get('/v1/thread'))['events'] as List).cast<Json>();
        _setLast(ev.isEmpty ? '' : ev.last['id'] as String);
      } catch (_) {}
    }
    unawaited(_eventsLoop());
    unawaited(outbox.drain());
  }

  Future<void> close() async {
    _closed = true;
    await _sock?.close();
    await _detachOmi();
  }

  void _setLast(String id) {
    lastId = id;
    File('${dir.path}/events.last').writeAsStringSync(id, flush: true);
  }

  Future<void> _eventsLoop() async {
    final backoff = Backoff();
    while (!_closed) {
      try {
        final s = _sock = api.socket('/v1/events', lastId == null || lastId!.isEmpty ? null : {'after': lastId!});
        await for (final raw in s.messages) {
          if (!reachable) _back();
          backoff.reset();
          final e = jsonDecode(raw as String) as Json;
          _setLast(e['id'] as String);
          if (e['type'] == 'message' && e['notify'] == true) await notifier.show(e);
          _events.add(e);
        }
      } catch (_) {}
      reachable = false;
      _changed.add(null);
      if (_closed) return;
      await Future<void>.delayed(backoff.next());
    }
  }

  /// The server answers again: send what waited, in order.
  void _back() {
    reachable = true;
    _changed.add(null);
    unawaited(outbox.drain());
    unawaited(uplink.drain());
    final d = omi;
    if (d != null && omiConnected) {
      unawaited(syncStorage(d));
      unawaited(checkFirmware());
    }
  }

  // --- The Omi -------------------------------------------------------------

  final _omiSubs = <StreamSubscription>[];

  /// The link setup in flight, per Omi: one let go mid-setup neither holds up the next one's
  /// nor, ending late, frees the next one's to run twice.
  final _linking = Expando<Future<void>>();

  /// Drops the transport has reported, whichever Omi's: a link's setup that one fell in is
  /// not that link's (what it read can be the link before's).
  int _drops = 0;
  OmiDevice? _asking;

  /// Holds the Omi through [t] and keeps it streaming to the server: every
  /// link, the first and each after a drop, is set up the same way, and while
  /// there is none the transport is asked again until the Omi is back in
  /// range, an Omi out of range when the app starts included. A new Omi
  /// replaces the one held before.
  Future<OmiDevice> attachOmi(DeviceTransport t) async {
    await _detachOmi();
    final d = omi = OmiDevice(t)..listen();
    var down = false; // the transport reported this link dropped
    var lowTold = false; // this Omi's drop below the battery line is told
    _omiSubs
      ..add(t.connection.listen((up) {
        down = !up;
        if (up) {
          unawaited(_linked(d));
        } else {
          _drops++;
          _lost(d);
        }
      }))
      ..add(d.frames.listen(uplink.add))
      // A double-tap counts from the moment the button is subscribed, before the rest of the
      // link's setup is done, until the transport reports the link dropped.
      ..add(d.buttons.listen((code) async {
        if (code != buttonDouble || down) return;
        await outbox.add('POST', '/v1/taps', {'at': DateTime.now().toUtc().toIso8601String(), 'how': 'omi', 'line': null});
        await d.haptic(hapticShort);
      }))
      ..add(d.batteryLevels.listen((level) {
        // On the dock the level is the firmware's held one (battery.c battery_soc_policy), not the charge.
        if (d.charging != true) lowTold = _battery(level, lowTold);
        if (omiConnected) unawaited(postOmiState());
      }))
      // The Omi notifies its charging status on the subscribe, inside the link's setup
      // (transport.c charging_status_ccc_config_changed_handler): what comes before the link is
      // up goes in the report _link sends, never as an Omi out of range.
      ..add(d.chargingChanges.listen((_) {
        if (omiConnected) unawaited(postOmiState());
      }));
    try {
      await t.connect();
      await _linked(d);
    } catch (_) {}
    if (!omiConnected) {
      await postOmiState();
      unawaited(_ask(d));
    }
    return d;
  }

  Future<void> _detachOmi() async {
    final d = omi;
    omi = null;
    omiConnected = false;
    _offer = null; // an offer is the Omi's it was made for
    _changed.add(null); // the link and the offer shown were this Omi's
    for (final s in _omiSubs) {
      await s.cancel();
    }
    _omiSubs.clear();
    await d?.stop().catchError((_) {});
  }

  /// One link up: MTU, subscriptions and the clock, then live audio on a new
  /// socket and what was recorded meanwhile. Called by the transport's link
  /// event and by a connect that returns; both share one setup.
  Future<void> _linked(OmiDevice d) => _linking[d] ??= _link(d).whenComplete(() => _linking[d] = null);

  Future<void> _link(OmiDevice d) async {
    if (!identical(omi, d) || omiConnected) return;
    final drops = _drops;
    try {
      await d.link();
    } catch (_) {
      return; // the link dropped while being set up, or carries no audio: asked again
    }
    // A drop while it was set up: the Omi's revision, bootloader and the rest can be read off
    // the link before the one up now. Not this link's: asked again, set up from the start.
    if (!identical(omi, d) || drops != _drops) return;
    _links++;
    omiConnected = true;
    _changed.add(null);
    uplink
      ..codec = d.codec
      ..offsetMs = d.clockOffsetMs
      ..restart();
    await postOmiState();
    unawaited(syncStorage(d));
    unawaited(checkFirmware());
  }

  void _lost(OmiDevice d) {
    if (!identical(omi, d) || !omiConnected) return;
    omiConnected = false;
    _changed.add(null); // the offer stood on this link
    unawaited(postOmiState());
    unawaited(_ask(d));
  }

  /// Asks the transport for the link until one is up.
  Future<void> _ask(OmiDevice d) async {
    if (identical(_asking, d)) return;
    _asking = d;
    final backoff = Backoff();
    try {
      while (identical(omi, d) && !omiConnected && !_closed) {
        try {
          await d.t.connect();
          await _linked(d);
        } catch (_) {}
        if (!omiConnected) await Future<void>.delayed(backoff.next());
      }
    } finally {
      if (identical(_asking, d)) _asking = null;
    }
  }

  /// Each level an Omi sends, as Omi's app reads it: below the line it is told once, a
  /// level above the line lets the next drop be told again, and the line itself does
  /// neither. [told] is whether this Omi's drop is told already, held per attached Omi (an
  /// Omi attached in its place has its own battery); returns it after [level].
  bool _battery(int level, bool told) {
    if (level > batteryLow) return false;
    if (level == batteryLow || told) return told;
    unawaited(notifier.battery(level));
    return true;
  }

  Future<void>? _omiReport; // the report in flight
  bool _omiAgain = false; // one more was asked for while it was

  /// Reports the Omi, one report in flight at a time: one asked for meanwhile goes when that
  /// one is answered and carries the Omi's state then, so the server keeps and the app shows
  /// the last state reported, whatever order two answers would have come back in.
  Future<void> postOmiState() {
    _omiAgain = _omiReport != null;
    return _omiReport ??= _reports();
  }

  Future<void> _reports() async {
    try {
      do {
        _omiAgain = false;
        await _report();
      } while (_omiAgain);
    } finally {
      _omiReport = null;
    }
  }

  /// One report; the server answers with the state it keeps, which goes on [events] as an
  /// omi event: the server adds no event for a report that changes nothing, and an app started
  /// afresh resumes the stream after its last event.
  Future<void> _report() async {
    final d = omi;
    if (d == null) return;
    try {
      final kept = await api.send('POST', '/v1/omi/state', json: {
        'connected': omiConnected,
        'battery': d.battery,
        'charging': omiConnected ? d.charging : null, // out of range nothing is known of it
        'model': d.model,
        'firmware': d.firmware,
        'clock_offset_ms': d.clockOffsetMs,
        'waiting_files': waitingFiles,
      });
      _events.add({...kept as Json, 'type': 'omi'});
    } catch (_) {}
  }

  bool _syncing = false;

  /// Moves every stored stretch from the Omi to the server; each is deleted
  /// from the Omi only on the server's sha256 of exactly the bytes read.
  Future<void> syncStorage(OmiDevice d) async {
    // An update's link carries nothing else; an Omi let go since it was asked for is not synced
    // (its link's setup can end late), and does not hold off the held one's sync.
    if (_syncing || _installing || !identical(omi, d)) return;
    _syncing = true;
    try {
      while (omiConnected) {
        final files = await d.waiting();
        waitingFiles = files.length;
        await postOmiState();
        if (files.isEmpty) return;
        for (final f in files) {
          final r = await d.read(f);
          final acks = <String>[];
          for (final run in r.runs) {
            final res = await api.send('POST', '/v1/audio/files', raw: run.body, headers: {
              'X-Omi-File-Index': '${f.index}',
              'X-Omi-File-Timestamp': '${run.deviceMs}',
              'X-Omi-Clock-Offset-Ms': '${d.clockOffsetMs}',
              'X-Omi-Codec': '${d.codec}',
            });
            final sha = (res as Json?)?['sha256'];
            if (sha is! String) return;
            acks.add(sha);
          }
          if (!await d.delete(r, acks)) return;
        }
      }
    } catch (_) {
      // Unreachable server or a stalled read: the stretch stays on the Omi.
    } finally {
      _syncing = false;
    }
  }

  // --- The Omi's firmware (n.firmware) --------------------------------------

  /// Links set up so far, whichever Omi (each link is one Omi's): an offer is bound to the one
  /// it was made on.
  int _links = 0;
  FirmwareOffer? _offer;
  bool _installing = false;

  /// The package whose install failed, per Omi: offered to that Omi again it shows as failed,
  /// whatever its checks answered between.
  final _failed = Expando<String>();

  /// The release's firmware package as the Omi page offers it, while it is being installed or
  /// while it can be: made on the link up now and naming the bootloader this link measured;
  /// null otherwise. The card shows it and the install starts from it.
  FirmwareOffer? get firmware {
    final f = _offer;
    return f == null || f.installing || _stands(f) ? f : null;
  }

  /// Whether [f] can go to the Omi now: made on the link up now, and naming the bootloader this
  /// link measured.
  bool _stands(FirmwareOffer f) => f.link == _links && omiConnected && f.bootloaders.contains(omi?.bootloader);

  /// What Omi's app asks Omi's servers for, asked of the owner's server with the linked Omi's
  /// measured bootloader (Omi_CV1_v3.0.26 app/lib/backend/http/api/device.dart sends
  /// bootloader_sha256 only when it is valid; an unknown loader asks nothing), then matched
  /// against the Omi: its DIS model and firmware revision (G004), its bootloader, which must be
  /// one the package's tag approves (the tag's omi/firmware/bootloader/cv1-bootloader-policy.json
  /// approved_boot_sha256, served as "bootloaders": on another loader an uploaded image can be
  /// erased instead of installed, Omi_CV1_v3.0.26 omi/firmware/docs/cv1-bootloader.md), and the
  /// image it runs. The answer is kept only for the link it was asked on.
  Future<void> checkFirmware() async {
    final d = omi, n = _links;
    final loader = d?.bootloader;
    if (d == null || !omiConnected || _installing) return;
    FirmwareOffer? offer;
    try {
      if (loader != null) {
        final f = await api.get('/v1/firmware', {'bootloader': loader}) as Json;
        if (f['model'] == d.model && f['firmware'] == d.firmware) {
          offer = FirmwareOffer(f, n);
          offer.failed = offer.package == _failed[d];
          if (_installing || n != _links || !omiConnected) return; // the link it began on is gone: nothing is asked of its Omi
          final running = (await d.smp.list()).where((s) => s.active);
          if (offer.images.every((im) => running.any((s) => s.image == im.index && sameBytes(s.hash, im.hash)))) offer = null;
        }
      }
    } catch (_) {
      offer = null; // no package, no server, or no SMP on this Omi: nothing to install
    }
    if (_installing || n != _links || !omiConnected) return; // asked on a link gone since
    _offer = offer;
    _changed.add(null);
  }

  /// Installs the offered package as Omi's app does (startMCUDfu): the images from the server,
  /// the MCUboot update over SMP, then, once the Omi has restarted into it and linked again,
  /// its image list read afresh; only a running image with the package's hash counts.
  Future<void> installFirmware() async {
    final f = firmware, d = omi;
    if (f == null || d == null || _installing || !f.batteryAllows(d.battery, d.charging)) return;
    _installing = true;
    f
      ..failed = false
      ..progress = 0
      ..installing = true;
    _changed.add(null);
    try {
      final images = <FirmwareImage>[];
      for (final im in f.images) {
        final image = FirmwareImage(im.index, im.hash, await api.bytes('/v1/firmware/images/${im.index}', {'bootloader': d.bootloader ?? ''}));
        // The server can have updated since the offer: only the image the offer names goes up,
        // as long as the offer says it is.
        if (image.data.length != im.size || !image.whole) throw StateError('not the offered image');
        images.add(image);
      }
      final back = Completer<void>();
      var dropped = false;
      final sub = d.t.connection.listen((up) {
        if (!up) dropped = true;
      });
      // The wait ends when the Omi is back on a link, or let go: it is not waited for then.
      final relinked = changed.listen((_) {
        if ((!identical(omi, d) || dropped && omiConnected) && !back.isCompleted) back.complete();
      });
      try {
        // The images took time to come, and the upload takes more: every write asks whether the
        // offer still stands. A drop ends that for good (the next link is another, measuring
        // anew), and so does another Omi taking this one's place.
        await dfu(d.smp, images, live: () => _stands(f), progress: (p) {
          f.progress = p;
          _changed.add(null);
        });
        // The restart drops the link and the Omi comes back on the new image; Omi's app waits
        // three minutes for it (verifyFirmwareInstallation).
        if (!omiConnected || dropped) {
          dropped = true;
          if (omiConnected && !back.isCompleted) back.complete();
        }
        await back.future.timeout(firmwareVerifyWait);
      } finally {
        unawaited(sub.cancel());
        unawaited(relinked.cancel());
      }
      // The link that ended the wait can be another Omi's, attached while this one restarted:
      // what that one runs is not this update's answer, and nothing more is asked of this one.
      if (!identical(omi, d)) throw StateError('the Omi was let go');
      final running = (await d.smp.list()).where((s) => s.active);
      if (!images.every((im) => running.any((s) => s.image == im.index && sameBytes(s.hash, im.hash)))) throw StateError('not installed');
      _offer = null;
    } catch (_) {
      f
        ..installing = false
        ..failed = true;
    } finally {
      _installing = false;
      _failed[d] = f.failed ? f.package : null;
      _changed.add(null);
    }
    // The update restarted the Omi onto a new link (or failed on this one), or another Omi took
    // its place while it ran, its link-time check skipped: what can be installed now is the
    // held link's own check's answer.
    if (f.failed || !identical(omi, d)) await checkFirmware();
    if (omi != null && omiConnected) unawaited(syncStorage(omi!));
  }
}

/// Omi's app waits this long for the Omi to come back after an update (firmware_install_verification.dart).
const firmwareVerifyWait = Duration(minutes: 3);

/// The lowest battery an update starts at (Omi's app, firmware_update_battery.dart kFirmwareUpdateMinBattery).
const firmwareMinBattery = 30;

/// GET /v1/firmware as the card shows it, with the install's progress.
class FirmwareOffer {
  FirmwareOffer(Json j, this.link)
      : tag = j['tag'] as String? ?? '',
        bootloaders = [for (final b in j['bootloaders'] as List? ?? const []) if (b is String) b],
        version = j['firmware'] as String? ?? '',
        package = [for (final im in (j['images'] as List? ?? const []).cast<Json>()) '${im['image']}:${im['hash']}'].join(' '),
        images = [
          for (final im in (j['images'] as List? ?? const []).cast<Json>())
            (index: (im['image'] as num).toInt(), hash: _hex(im['hash'] as String), size: (im['size'] as num?)?.toInt()),
        ];
  final String tag, version;

  /// The images offered, as one string: two offers of one package share it.
  final String package;

  /// The installed-bootloader digests the package's tag approves (64 lowercase hex).
  final List<String> bootloaders;
  final List<({int index, Uint8List hash, int? size})> images;

  /// The link it was made on (Link's count of links set up).
  final int link;
  bool installing = false, failed = false;
  double progress = 0;

  /// Omi's app starts an update while the Omi charges, or on a known battery at or above its
  /// threshold (firmware_update_battery.dart canStartFirmwareUpdate).
  bool batteryAllows(int battery, bool? charging) => charging == true || battery >= firmwareMinBattery;

  static Uint8List _hex(String s) => Uint8List.fromList([for (var i = 0; i + 1 < s.length; i += 2) int.parse(s.substring(i, i + 2), radix: 16)]);
}
