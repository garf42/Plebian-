// What the app needs from the phone, behind small interfaces so tests run the
// same code with stand-ins: secure storage, the device key, notifications,
// the background service, and pairing.
import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:biometric_signature/biometric_signature.dart';
import 'package:flutter/services.dart';
import 'package:flutter_local_notifications/flutter_local_notifications.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:http/http.dart' as http;
import 'package:just_audio/just_audio.dart';

import 'api.dart';
import 'link.dart';
import 'node.dart';
import 'strings.dart';

/// Server address, token and paired Omi, kept in the phone's secure storage.
abstract class Vault {
  Future<String?> read(String key);
  Future<void> write(String key, String value);
}

class SecureVault implements Vault {
  static const _s = FlutterSecureStorage();
  @override
  Future<String?> read(String key) => _s.read(key: key);
  @override
  Future<void> write(String key, String value) => _s.write(key: key, value: value);
}

class MemoryVault implements Vault {
  final m = <String, String>{};
  @override
  Future<String?> read(String key) async => m[key];
  @override
  Future<void> write(String key, String value) async => m[key] = value;
}

/// The device key: ECDSA P-256, made in the phone's secure hardware.
abstract class Signer {
  /// base64 SPKI DER of the public key (made on first call).
  Future<String> publicKey();

  /// base64 ASN.1 ECDSA-SHA256 over [body], behind the owner's fingerprint.
  Future<String> sign(Uint8List body);
}

/// Android Keystore (StrongBox when present); signing needs BiometricPrompt.
class KeystoreSigner implements Signer {
  KeystoreSigner([BiometricSignature? keystore]) : _b = keystore ?? BiometricSignature();
  final BiometricSignature _b;

  /// The key is made once and read after, so a re-pair or a second caller registers the
  /// key the phone signs with. A key the system invalidated (a fingerprint enrolled since)
  /// is made again: it can sign nothing.
  @override
  Future<String> publicKey() async {
    final have = await _b.getKeyInfo(checkValidity: true, keyFormat: KeyFormat.base64);
    final k = have.publicKey;
    if (have.exists == true && have.isValid != false && k != null) return k;
    final r = await _b.createKeys(
      config: CreateKeysConfig(
        signatureType: SignatureType.ecdsa,
        enforceBiometric: false,
        requireAuthentication: true,
        setInvalidatedByBiometricEnrollment: true,
        useDeviceCredentials: false,
        enableDecryption: false,
      ),
      keyFormat: KeyFormat.base64,
    );
    final made = r.publicKey;
    if (made == null) throw StateError(r.error ?? 'key');
    return made;
  }

  @override
  Future<String> sign(Uint8List body) async {
    final r = await _b.createSignatureFromBytes(payload: body, signatureFormat: SignatureFormat.base64);
    final s = r.signature;
    if (s == null) throw StateError(r.error ?? 'signature');
    return s;
  }
}

/// Phone notifications for messages the agent starts, tapping one opens Chat at
/// that message; and for the Omi's battery dropping below the line, tapping it opens
/// the Omi page.
class PhoneNotifier implements Notifier {
  PhoneNotifier(this.onOpen);

  /// An event id, or [omi].
  final void Function(String payload) onOpen;
  static const omi = 'omi';
  final _p = FlutterLocalNotificationsPlugin();
  int _n = 0;

  Future<void> init() async {
    await _p.initialize(
      settings: const InitializationSettings(android: AndroidInitializationSettings('@mipmap/ic_launcher')),
      onDidReceiveNotificationResponse: (r) {
        if (r.payload != null) onOpen(r.payload!);
      },
    );
    await _p.resolvePlatformSpecificImplementation<AndroidFlutterLocalNotificationsPlugin>()?.requestNotificationsPermission();
    final launch = await _p.getNotificationAppLaunchDetails();
    final id = launch?.notificationResponse?.payload;
    if (launch?.didNotificationLaunchApp == true && id != null) onOpen(id);
  }

  @override
  Future<void> show(Json e) => _p.show(
        id: _n++,
        title: S.plebian,
        body: e['text'] as String? ?? '',
        payload: e['id'] as String,
        notificationDetails: const NotificationDetails(
          android: AndroidNotificationDetails('messages', S.messages, importance: Importance.high, priority: Priority.high),
        ),
      );

  /// The battery notification's title and body: a label and the level, nothing explained.
  static (String, String) batteryText(int level) => (S.omi, '${S.battery} $level%');

  /// As Omi's app raises it (its one channel at the default importance), in labels and counts.
  @override
  Future<void> battery(int level) {
    final (title, body) = batteryText(level);
    return _p.show(
      id: _n++,
      title: title,
      body: body,
      payload: omi,
      notificationDetails: const NotificationDetails(android: AndroidNotificationDetails('battery', S.battery)),
    );
  }
}

/// The foreground service (type connectedDevice) that keeps this engine — and
/// with it the Omi link and the server link — alive with the app closed.
abstract final class LinkService {
  static const _ch = MethodChannel('org.plebian.app/service');
  static Future<void> start() => _call('start');

  /// Asks the system to leave Plebian out of battery optimization (its own
  /// dialog), as Omi's app does when its pendant's background link starts.
  static Future<void> unrestricted() => _call('unrestricted');

  /// Opens a change's hands-on link (PL-06) in the phone's browser; https only.
  static Future<void> view(String url) => Uri.tryParse(url)?.scheme == 'https' ? _call('view', url) : Future.value();

  /// Opens the tailnet node's login URL in the phone's browser: https, or plain http from
  /// a control server other than Tailscale's that serves it so.
  static Future<void> join(String url) => const ['https', 'http'].contains(Uri.tryParse(url)?.scheme) ? _call('join', url) : Future.value();

  /// App-private storage Android leaves out of Auto Backup (Context.noBackupFilesDir);
  /// null off Android.
  static Future<String?> noBackupDir() async {
    try {
      return await _ch.invokeMethod<String>('noBackupDir');
    } on MissingPluginException {
      return null;
    } on PlatformException {
      return null;
    }
  }

  static Future<void> _call(String method, [Object? args]) async {
    try {
      await _ch.invokeMethod<void>(method, args);
    } on MissingPluginException {
      // Tests and hosts without the Android service.
    } on PlatformException {
      // No app on the phone opens the link.
    }
  }
}

// --- Pairing ----------------------------------------------------------------------

/// `plebian://pair?addr=HOST:PORT&code=CODE` → (base URL, code); null otherwise. A link holds
/// no whitespace, so what a terminal's wrap put in a copied one (line breaks, indents) goes.
(Uri, String)? parsePair(String s) {
  final u = Uri.tryParse(s.replaceAll(RegExp(r'\s'), ''));
  if (u == null || u.scheme != 'plebian' || u.host != 'pair') return null;
  final addr = u.queryParameters['addr'] ?? '', code = u.queryParameters['code'] ?? '';
  // The port is read from the text: Uri drops a scheme's default one, and the tailnet's is 80.
  final base = Uri.tryParse('http://$addr');
  if (code.isEmpty || base == null || base.host.isEmpty || !RegExp(r':\d+$').hasMatch(addr) || base.path.isNotEmpty) return null;
  return (base, code);
}

/// The phone's name, as pairing gives it to the box and the node to the tailnet.
String deviceName() => '${Platform.operatingSystem} ${Platform.localHostname}';

/// Registers this phone's device key with the server and keeps the token. The node is
/// aimed at the box first, so the pairing call itself rides it.
Future<void> pair(Vault vault, Signer signer, Uri base, String code, {http.Client? client, PhoneNode? node}) async {
  node?.follow(base);
  final api = HttpApi(base, null, client);
  final res = await api.send('POST', '/v1/pair', json: {
    'code': code,
    'public_key': await signer.publicKey(),
    'name': deviceName(),
  }) as Json;
  await vault.write('server', base.toString());
  await vault.write('token', res['token'] as String);
  await vault.write('device_id', res['device_id'] as String);
}

/// A signed admin action: the body carries a fresh nonce and time, and the
/// signature covers exactly the bytes sent.
Future<dynamic> signed(Api api, Signer signer, String path, Json body) async {
  final nonce = List.generate(16, (_) => Random.secure().nextInt(256).toRadixString(16).padLeft(2, '0')).join();
  final bytes = Uint8List.fromList(utf8.encode(jsonEncode({...body, 'nonce': nonce, 'at': DateTime.now().toUtc().toIso8601String()})));
  final sig = await signer.sign(bytes);
  return api.send('POST', path, raw: bytes, headers: {'X-Plebian-Signature': sig, 'Content-Type': 'application/json'});
}

/// Plays one stretch's original audio (Ogg Opus from /v1/blobs).
abstract class Player {
  Future<void> play(Uint8List ogg);
  Future<void> pause();
  Stream<double> get progress; // 0..1
}

class PhonePlayer implements Player {
  AudioPlayer? _p;
  Uint8List? _loaded;
  final _progress = StreamController<double>.broadcast();
  @override
  Stream<double> get progress => _progress.stream;

  @override
  Future<void> play(Uint8List ogg) async {
    final p = _p ??= AudioPlayer()
      ..positionStream.listen((pos) {
        final d = _p?.duration;
        if (d != null && d.inMilliseconds > 0) _progress.add(pos.inMilliseconds / d.inMilliseconds);
      });
    if (!identical(_loaded, ogg)) {
      await p.setAudioSource(_Bytes(ogg));
      _loaded = ogg;
    }
    await p.play();
  }

  @override
  Future<void> pause() async => _p?.pause();
}

// ignore: experimental_member_use
class _Bytes extends StreamAudioSource {
  _Bytes(this.b);
  final Uint8List b;
  @override
  // ignore: experimental_member_use
  Future<StreamAudioResponse> request([int? start, int? end]) async {
    final s = start ?? 0, e = end ?? b.length;
    // ignore: experimental_member_use
    return StreamAudioResponse(
        sourceLength: b.length, contentLength: e - s, offset: s, stream: Stream.value(b.sublist(s, e)), contentType: 'audio/ogg');
  }
}

/// Packet sizes of an Ogg Opus stream, read from its page segment tables
/// (RFC 3533): a waveform of the stretch without decoding it. Opus is
/// variable-rate, so louder, busier speech makes bigger packets.
List<int> oggPacketSizes(Uint8List b) {
  final sizes = <int>[];
  var i = 0, run = 0;
  while (i + 27 <= b.length && b[i] == 0x4F && b[i + 1] == 0x67 && b[i + 2] == 0x67 && b[i + 3] == 0x53) {
    final n = b[i + 26];
    if (i + 27 + n > b.length) break;
    var body = 0;
    for (var k = 0; k < n; k++) {
      final lace = b[i + 27 + k];
      body += lace;
      run += lace;
      if (lace < 255) {
        sizes.add(run);
        run = 0;
      }
    }
    i += 27 + n + body;
  }
  return sizes.length > 2 ? sizes.sublist(2) : const []; // after OpusHead and OpusTags
}
