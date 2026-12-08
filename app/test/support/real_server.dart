// The server under test (server/cmd/plebian, built from this commit) on a fresh root
// beside its fixtures, started by tests/seams/serve.sh, and what the app takes from the
// phone, on the host: the seam drivers run the app's own client code against it with
// nothing standing in for either side.
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:http/http.dart' as http;
import 'package:plebian/api.dart';
import 'package:plebian/services.dart';

/// Why the real server can't run here (null: it can). In CI it always runs: there a
/// missing program fails the driver instead of skipping it.
String? get realServerSkip {
  final env = Platform.environment;
  if (_needs.every((k) => (env[k] ?? '').isNotEmpty)) return null;
  return env['CI'] == 'true' ? null : '${_needs.join(', ')} are not set';
}

/// The server program, the fixtures CLI, the speech models (the Omi's talk lands as heard
/// rows) and restic (the Backups card): tests/seams/serve.sh lays them into the root.
const _needs = ['PLEBIAN_BIN', 'FIXTURE_BIN', 'SPEECH_DIR', 'RESTIC_BIN'];

class RealServer {
  RealServer._(this.info, this.dir, this.began, this.up);
  final Json info;
  final Directory dir;

  /// The host's clock before serve.sh ran and once it answered.
  final DateTime began, up;

  Uri get base => Uri.parse('http://${info['addr']}');
  String get link => info['link'] as String;
  String get root => info['root'] as String;
  Json fixture(String kind) => (info['fixtures'] as Json)[kind] as Json;
  Uri at(String kind, [String path = '']) => Uri.parse('http://${fixture(kind)['addr']}$path');
  String get log => File('${dir.path}/serve.log').readAsStringSync();

  static Future<RealServer> start() async {
    for (final k in _needs) {
      if ((Platform.environment[k] ?? '').isEmpty) throw StateError('$k is not set: the seam drivers run the server under test');
    }
    final dir = Directory.systemTemp.createTempSync('plebian-seam');
    final began = DateTime.now();
    final r = await Process.run(File('../tests/seams/serve.sh').absolute.path, [dir.path]);
    if (r.exitCode != 0) throw StateError('tests/seams/serve.sh: ${r.stderr}');
    return RealServer._(jsonDecode((r.stdout as String).trim().split('\n').last) as Json, dir, began, DateTime.now());
  }

  /// Stops the server and its fixtures; KEEP_SEAM leaves them running to look into.
  Future<void> close() async {
    if (Platform.environment.containsKey('KEEP_SEAM')) return stderr.writeln('kept: ${dir.path} ${info['addr']}');
    for (final p in (info['pids'] as List).cast<int>()) {
      Process.killPid(p);
    }
  }

  final _c = HttpClient();

  /// A fixture's control call; a refusal stops the driver there.
  Future<dynamic> control(String kind, String path, [Object? body, String? contentType]) async {
    final q = await _c.openUrl(body == null ? 'GET' : 'POST', at(kind, path));
    if (body != null) {
      q.headers.contentType = contentType == null ? ContentType.json : ContentType.parse(contentType);
      q.write(body is String ? body : jsonEncode(body));
    }
    final res = await q.close();
    final text = await res.transform(utf8.decoder).join();
    if (res.statusCode >= 300) throw StateError('$kind $path: ${res.statusCode} $text');
    return text.isEmpty ? null : jsonDecode(text);
  }

  /// Moves the server's clock (the time fixture) forward.
  Future<void> advance(Duration d) => control('time', '/control/advance', {'ms': d.inMilliseconds});

  /// The server's clock now.
  Future<DateTime> now() async => DateTime.fromMillisecondsSinceEpoch(((await control('time', '/now')) as Json)['unix_ms'] as int, isUtc: true);
}

/// The device key behind the app's Signer interface, made and used by openssl: an ECDSA
/// P-256 key, its public half as base64 SPKI DER, ASN.1 ECDSA-SHA256 signatures, as the
/// phone's keystore makes them.
class OpensslSigner implements Signer {
  OpensslSigner() : dir = Directory.systemTemp.createTempSync('plebian-key');
  final Directory dir;
  int _n = 0;
  String get _key => '${dir.path}/device.pem';

  Future<List<int>> _ssl(List<String> args) async {
    final r = await Process.run('openssl', args, stdoutEncoding: null);
    if (r.exitCode != 0) throw StateError('openssl ${args.first}: ${r.stderr}');
    return r.stdout as List<int>;
  }

  @override
  Future<String> publicKey() async {
    if (!File(_key).existsSync()) await _ssl(['ecparam', '-name', 'prime256v1', '-genkey', '-noout', '-out', _key]);
    return base64.encode(await _ssl(['ec', '-in', _key, '-pubout', '-outform', 'DER']));
  }

  @override
  Future<String> sign(Uint8List body) async {
    final f = File('${dir.path}/body${_n++}')..writeAsBytesSync(body);
    return base64.encode(await _ssl(['dgst', '-sha256', '-sign', _key, f.path]));
  }
}

/// One call the app made and what came back.
class Exchange {
  Exchange(this.method, this.path, this.query, this.body, this.headers);
  final String method, path;
  final Map<String, String>? query;
  final Object? body; // the JSON sent, or the exact bytes
  final Map<String, String> headers;
  int? status;
  Object? response;
  @override
  String toString() => '$method $path ${body is Uint8List ? '<${(body as Uint8List).length} bytes>' : jsonEncode(body)} → $status';
}

/// An HTTP client recording what it was answered (pair takes one).
class RecordingClient extends http.BaseClient {
  final _inner = http.Client();
  final calls = <Exchange>[];
  @override
  Future<http.StreamedResponse> send(http.BaseRequest r) async {
    final res = await _inner.send(r);
    final body = await res.stream.toBytes();
    calls.add(Exchange(r.method, r.url.path, null, null, r.headers)
      ..status = res.statusCode
      ..response = body.isEmpty ? null : jsonDecode(utf8.decode(body)));
    return http.StreamedResponse(Stream.value(body), res.statusCode, headers: res.headers, request: r);
  }
}

/// The app's Api, recording every call and its answer on the way through.
class Recording implements Api {
  Recording(this.inner);
  final Api inner;
  final calls = <Exchange>[];

  /// What the app sent: its reads (GET, blobs, sockets) are not sends, and a screen may read the path it sends to.
  List<Exchange> get sends => [for (final x in calls) if (x.method != 'GET') x];

  @override
  Uri get base => inner.base;

  Future<T> _run<T>(Exchange x, Future<T> Function() f) async {
    calls.add(x);
    try {
      final r = await f();
      x
        ..status = 200
        ..response = r;
      return r;
    } on ApiError catch (e) {
      x.status = e.status;
      rethrow;
    }
  }

  @override
  Future<dynamic> get(String path, [Map<String, String>? query]) => _run(Exchange('GET', path, query, null, const {}), () => inner.get(path, query));

  @override
  Future<dynamic> send(String method, String path, {Object? json, Uint8List? raw, Map<String, String> headers = const {}}) =>
      _run(Exchange(method, path, null, raw ?? json, headers), () => inner.send(method, path, json: json, raw: raw, headers: headers));

  @override
  Future<Uint8List> bytes(String path, [Map<String, String>? query]) =>
      _run(Exchange('GET', path, query, null, const {}), () => inner.bytes(path, query));

  @override
  Sock socket(String path, [Map<String, String>? query]) {
    calls.add(Exchange('GET', path, query, null, const {}));
    return inner.socket(path, query);
  }
}
