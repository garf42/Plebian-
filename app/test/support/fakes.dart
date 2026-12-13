// A fake server answering fixture JSON, and the app model wired to it, so
// widget tests drive the real screens and see every request they make.
import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/api.dart';
import 'package:plebian/device/transport.dart';
import 'package:plebian/link.dart';
import 'package:plebian/main.dart';
import 'package:plebian/model.dart';
import 'package:plebian/node.dart';
import 'package:plebian/services.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/shape.dart';

import 'fake_node.dart';
import 'fixtures.dart';
import 'mem_transport.dart';

class Call {
  Call(this.method, this.path, this.body, this.headers);
  final String method, path;
  final Object? body;
  final Map<String, String> headers;
  @override
  String toString() => '$method $path ${body is Uint8List ? '<${(body as Uint8List).length} bytes>' : jsonEncode(body)}';
}

class FakeSock implements Sock {
  final _in = StreamController<dynamic>();
  final sent = <Object>[];
  @override
  Stream<dynamic> get messages => _in.stream;
  @override
  void add(Object data) => sent.add(data);
  void push(Object data) => _in.add(data);

  /// The server closes the socket.
  Future<void> end() => _in.close();
  @override
  Future<void> close() async {}
}

class FakeApi implements Api {
  // Its own map of the routes, so what a test or the door changes in it stays in this fake.
  FakeApi([Map<String, Object?>? routes]) : routes = {...routes ?? fixtures()};
  final Map<String, Object?> routes;
  final calls = <Call>[];
  final socks = <String, FakeSock>{};

  /// The query of each GET, by path, the last one asked.
  final queries = <String, Map<String, String>?>{};

  /// Every path read (GET, blob, socket), in order.
  final reads = <String>[];

  /// The paths read as bytes (blobs, firmware images), not as JSON.
  final bytesRead = <String>{};
  bool down = false;

  /// Bytes by path (`/v1/firmware/images/0`); any other path answers the Ogg fixture.
  final blobs = <String, Uint8List>{};

  /// Answers `/v1/audio/files` (default: the sha256 of the body, as the server does).
  Object? Function(Uint8List body)? onFile;

  @override
  Uri get base => Uri.parse('http://127.0.0.1:1');

  @override
  Future<dynamic> get(String path, [Map<String, String>? query]) async {
    if (down) throw const SocketException('down');
    reads.add(path);
    queries[path] = query;
    final r = routes['GET $path'];
    if (r == null || (path == '/v1/firmware' && !_named(query))) throw ApiError(404);
    return jsonDecode(jsonEncode(r));
  }

  @override
  Future<dynamic> send(String method, String path, {Object? json, Uint8List? raw, Map<String, String> headers = const {}}) async {
    if (down) throw const SocketException('down');
    calls.add(Call(method, path, raw ?? json, headers));
    if (path == '/v1/audio/files') return (onFile ?? (b) => {'sha256': sha256Hex(b)})(raw!);
    if (path == '/v1/omi/state' && !routes.containsKey('$method $path')) return omiKept(json! as Json);
    if (path == '/v1/admin/door') return _door('${((raw == null ? json : jsonDecode(utf8.decode(raw))) as Map?)?['door']}');
    final r = routes['$method $path'];
    return r == null ? {'ok': true} : jsonDecode(jsonEncode(r));
  }

  @override
  Future<Uint8List> bytes(String path, [Map<String, String>? query]) async {
    if (down) throw const SocketException('down');
    reads.add(path);
    bytesRead.add(path);
    queries[path] = query;
    if (path.startsWith('/v1/firmware/images/')) {
      final images = (routes['GET /v1/firmware'] as Map?)?['images'] as List? ?? const [];
      if (!_named(query) || !images.any((im) => '${(im as Map)['image']}' == path.split('/').last)) throw ApiError(404);
    }
    return blobs[path] ?? Uint8List.fromList(oggFixture);
  }

  /// The server's gate on the package and on each image it holds (API.md): the request names a
  /// bootloader the package names.
  bool _named(Map<String, String>? query) =>
      ((routes['GET /v1/firmware'] as Map?)?['bootloaders'] as List? ?? const []).contains(query?['bootloader']);

  @override
  Sock socket(String path, [Map<String, String>? query]) {
    reads.add(path);
    return socks[path] = FakeSock();
  }

  List<Call> sent(String path) => [for (final c in calls) if (c.path == path) c];

  /// The door as the server keeps it (api-door): open answers the URL and a token once and
  /// lists the door connected with its URL; close answers nothing and lists it not connected.
  Object? _door(String act) {
    setDoor(this, act == 'open' ? {'status': 'connected', 'url': doorUrl} : {'status': 'not connected'});
    return act == 'open' ? jsonDecode(jsonEncode(routes['POST /v1/admin/door'])) : <String, dynamic>{};
  }
}

/// The server's door card as [door] gives it (its id and required kept), every other card as it was.
void setDoor(FakeApi api, Map<String, Object?> door) {
  final setup = api.routes['GET /v1/setup']! as Map;
  api.routes['GET /v1/setup'] = {
    ...setup,
    'cards': [
      for (final c in setup['cards'] as List) (c as Map)['id'] == 'door' ? {'id': 'door', 'required': false, ...door} : c,
    ],
  };
}

/// POST /v1/omi/state's answer as the server gives it (server/audio OmiState): the report kept
/// with the state it means and when it came.
Json omiKept(Json report) => {
      ...report,
      'state': report['connected'] != true ? 'out_of_range' : ((report['waiting_files'] as num) > 0 ? 'syncing' : 'live'),
      'at': DateTime.now().toUtc().toIso8601String(),
    };

class FakeNotifier implements Notifier {
  final shown = <Json>[];
  final batteries = <int>[];
  @override
  Future<void> show(Json event) async => shown.add(event);
  @override
  Future<void> battery(int level) async => batteries.add(level);
}

class FakeSigner implements Signer {
  final signedBodies = <Uint8List>[];
  @override
  Future<String> publicKey() async => testPublicKey;
  @override
  Future<String> sign(Uint8List body) async {
    signedBodies.add(body);
    return 'c2lnbmVk';
  }
}

class FakePlayer implements Player {
  final played = <int>[];
  @override
  Future<void> play(Uint8List ogg) async => played.add(ogg.length);
  @override
  Future<void> pause() async {}
  @override
  Stream<double> get progress => const Stream.empty();
}

/// A paired app model on [api], with no real I/O but the outbox file.
Future<AppModel> model(FakeApi api, {Notifier? notifier, DeviceTransport Function(String)? radio, Stream<(String, String)> Function()? scan}) async {
  final dir = Directory.systemTemp.createTempSync('plebian');
  final link = Link(api: api, dir: dir, notifier: notifier ?? FakeNotifier());
  final vault = MemoryVault();
  final m = AppModel(
    api: api,
    link: link,
    signer: FakeSigner(),
    omi: OmiPairing(link, vault,
        scan: scan ?? () => Stream.value(('AA:BB', 'Omi')), radio: radio ?? (_) => MemTransport(firmware: '1.0.0'), stopScan: () async {}),
    player: FakePlayer(),
    vault: vault,
  );
  await m.load();
  await link.start();
  return m;
}

/// Records pushes and pops.
class NavLog extends NavigatorObserver {
  int events = 0;
  @override
  void didPush(Route route, Route? previousRoute) => events++;
  @override
  void didPop(Route route, Route? previousRoute) => events++;
}

/// The app as main.dart composes it (its own root), paired, with [screen]
/// first, lit by [tuned]: the artifact's look unless a test passes another.
/// The phone's tailnet node is [node], not yet joined unless the test passes another.
Widget host(AppModel m, Widget screen, {NavLog? nav, Scene? scene, Look tuned = look, PhoneNode? node}) => root(
    scene: scene ?? Scene(),
    model: m,
    vault: m.vault,
    signer: m.signer,
    node: node ?? PhoneNode.held(FakeNode(), m.vault, (_) async {}),
    home: screen,
    observers: [?nav],
    tuned: tuned);

/// The artifact's look with its day cycle held, so a screen can settle: the
/// light stands at the reference's hour (5.25). A test that is not about the
/// light passes it to host() where it is read.
const still = Look(cycleDay: false);

/// A phone-sized screen at [textScale].
void phone(WidgetTester t, {double textScale = 1}) {
  t.view.physicalSize = const Size(1080, 2400);
  t.view.devicePixelRatio = 2.625;
  t.platformDispatcher.textScaleFactorTestValue = textScale;
  addTearDown(t.view.reset);
  addTearDown(t.platformDispatcher.clearTextScaleFactorTestValue);
}
