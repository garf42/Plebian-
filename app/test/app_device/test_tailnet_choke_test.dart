// The one choke point (G301, D33-D35): every client the app makes (REST, the events and
// live-audio sockets, pairing) connects through the factory PhoneNode.install puts in
// HttpOverrides.global. Every TCP connect the process makes is watched (IOOverrides);
// the node's socket is a unix-socket server standing in for the box. A client that
// connects any other way shows up as a TCP connect to the box's tailnet address.
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/api.dart';
import 'package:plebian/node.dart';
import 'package:plebian/services.dart';

import '../support/fake_node.dart';
import '../support/fakes.dart';

const _box = '100.64.0.1';

void main() {
  late Directory dir;
  late PhoneNode p;
  late FakeNode node;
  late HttpServer viaNode, viaOs;
  final heard = <String>[]; // requests the box served, by path and the way they came
  final tcp = <String>[]; // every TCP connect the app's clients made

  Future<HttpServer> serve(InternetAddress a, int port, String way) async {
    final s = await HttpServer.bind(a, port);
    s.listen((r) async {
      heard.add('$way ${r.uri.path}');
      if (WebSocketTransformer.isUpgradeRequest(r)) {
        final ws = await WebSocketTransformer.upgrade(r);
        ws.listen(ws.add);
        return;
      }
      await r.drain<void>();
      r.response.headers.contentType = ContentType.json;
      r.response.write(jsonEncode({'token': 't', 'device_id': 'd', 'ok': true}));
      await r.response.close();
    });
    return s;
  }

  /// Runs [body] with every TCP connect recorded. A connect to the box's tailnet address
  /// (the OS route) is sent to [viaOs], as a phone VPN would carry it; unix sockets go
  /// through untouched.
  Future<T> watched<T>(Future<T> Function() body) => IOOverrides.runWithIOOverrides(body, _Watch(tcp, () => viaOs.port));

  setUpAll(() async {
    dir = await Directory.systemTemp.createTemp('choke');
    node = FakeNode();
    p = await PhoneNode.install(MemoryVault(), dir: dir.path, node: node, view: (_) async {});
    await Directory(p.sockets).create(recursive: true);
    viaNode = await serve(InternetAddress('${p.sockets}/$_box:80', type: InternetAddressType.unix), 0, 'node');
    viaOs = await serve(InternetAddress.loopbackIPv4, 0, 'os');
  });

  tearDownAll(() async {
    await viaNode.close(force: true);
    await viaOs.close(force: true);
    await dir.delete(recursive: true);
  });

  setUp(() {
    heard.clear();
    tcp.clear();
    p.overrides.vpn = const [];
  });

  Future<void> everyClient(Api api) async {
    await api.get('/v1/status');
    await api.send('POST', '/v1/messages', json: {'text': 'x'});
    await api.bytes('/v1/blobs/b');
    for (final path in ['/v1/events', '/v1/audio']) {
      final s = api.socket(path);
      s.add('ping');
      expect(await s.messages.first.timeout(const Duration(seconds: 10)), 'ping');
      await s.close();
    }
  }

  test('every client the app makes connects through the one factory', () async {
    expect(HttpOverrides.current, same(p.overrides));
    await watched(() => everyClient(HttpApi(Uri.parse('http://$_box'), 't')));
    expect(tcp, isEmpty, reason: 'a client connected to the box outside the node');
    expect(heard, ['node /v1/status', 'node /v1/messages', 'node /v1/blobs/b', 'node /v1/events', 'node /v1/audio']);
  });

  // Only where a phone VPN (the Tailscale app) routes the box; otherwise the call fails at once.
  test('before the node runs, calls take the OS route', () async {
    final none = HttpApi(Uri.parse('http://$_box:8080'), 't'); // no socket for :8080 yet
    final sw = Stopwatch()..start();
    await expectLater(watched(() => none.get('/v1/status')), throwsA(isA<SocketException>()));
    expect(sw.elapsed, lessThan(const Duration(seconds: 1)), reason: 'without a route the call fails at once');
    expect(tcp, isEmpty);

    p.overrides.vpn = const ['100.64.0.0/10']; // the Tailscale app's route
    await watched(() => everyClient(none));
    expect(heard, ['os /v1/status', 'os /v1/messages', 'os /v1/blobs/b', 'os /v1/events', 'os /v1/audio']);
  });

  // An http_proxy in the environment (HttpClient's default findProxy reads it) would
  // carry the request and its bearer token to the proxy in the clear.
  test('a proxy in the environment carries nothing meant for the tailnet', () async {
    final proxy = await serve(InternetAddress.loopbackIPv4, 0, 'proxy');
    try {
      await HttpOverrides.runZoned(
        () => HttpApi(Uri.parse('http://$_box'), 't').get('/v1/status'),
        findProxyFromEnvironment: (_, _) => 'PROXY 127.0.0.1:${proxy.port}',
      );
      expect(heard, ['node /v1/status']);
    } finally {
      await proxy.close(force: true);
    }
  });

  test('the pairing call goes through the node', () async {
    final vault = MemoryVault();
    await watched(() => pair(vault, FakeSigner(), Uri.parse('http://$_box'), 'c', node: p));
    expect(heard, ['node /v1/pair']);
    expect(tcp, isEmpty);
    expect(await vault.read('token'), 't');
  });

  test('the node forwards only to the box the pairing link names', () async {
    node.targets.clear();
    await pair(MemoryVault(), FakeSigner(), Uri.parse('http://$_box'), 'c', node: p);
    expect(node.targets, ['$_box:80']);
    // a box at another kind of address leaves the node as it is
    await pair(MemoryVault(), FakeSigner(), Uri.parse('http://127.0.0.1:${viaOs.port}'), 'c', node: p);
    expect(node.targets, ['$_box:80']);
    for (final other in ['http://10.0.2.2:8080', 'http://192.168.1.5:8080', 'http://localhost:8080']) {
      expect(PhoneNode.target(Uri.parse(other)), isNull, reason: other);
    }
  });

  test('no file under lib/ makes a client or a socket except the choke point', () {
    // HttpClient() is made through the overrides; these connect around them.
    final made = RegExp(r'Socket\.(start)?[cC]onnect|RawSocket|SecureSocket|connectionFactory|HttpOverrides\.(global|runZoned)|IOOverrides');
    final found = [
      for (final f in Directory('lib').listSync(recursive: true).whereType<File>().where((f) => f.path.endsWith('.dart')))
        if (f.path != 'lib/device/tailnet.dart' && f.path != 'lib/node.dart')
          for (final (i, l) in f.readAsLinesSync().indexed)
            if (made.hasMatch(l) && !l.trimLeft().startsWith('//')) '${f.path}:${i + 1}: $l',
    ];
    expect(found, isEmpty);
  });
}

final class _Watch extends IOOverrides {
  _Watch(this.tcp, this.os);
  final List<String> tcp;
  final int Function() os;

  @override
  Future<ConnectionTask<Socket>> socketStartConnect(host, int port, {sourceAddress, int sourcePort = 0}) {
    final a = host is InternetAddress ? host : InternetAddress.tryParse('$host');
    if (a?.type == InternetAddressType.unix) return super.socketStartConnect(host, port);
    tcp.add('${a?.address ?? host}:$port');
    return super.socketStartConnect(a?.address == _box ? InternetAddress.loopbackIPv4 : host, a?.address == _box ? os() : port);
  }

  @override
  Future<Socket> socketConnect(host, int port, {sourceAddress, int sourcePort = 0, Duration? timeout}) {
    tcp.add('$host:$port');
    return super.socketConnect(host, port, timeout: timeout);
  }
}
