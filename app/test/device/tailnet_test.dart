// The app's tailnet node through dart:ffi and the choke point (lib/device/tailnet.dart),
// on a tailnet of the test's own: app/tailnet/cmd/testnet runs tailscale.com's test
// control server, a DERP relay with STUN on loopback and a stand-in box serving HTTP on
// port 80 of its tailnet address. The node joins it, and a real HTTP request and a
// WebSocket echo reach the box through dart:io's HttpClient with the choke point's
// connectionFactory; with the node stopped, the same client takes the ordinary route.
//
// Needs app/tailnet/build.sh linux (CI runs it first); skipped without it.
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/device/tailnet.dart';
import 'package:web_socket_channel/io.dart';

const _lib = 'tailnet/build/linux/libplebian_tailnet.so';
const _net = 'tailnet/build/linux/testnet';

/// The acceptance harness's allowance for any reaction (tests/acceptance/tailnet_test.go
/// joinWait).
const joinWait = Duration(seconds: 60);

String? get _skip => File(_lib).existsSync() && File(_net).existsSync()
    ? null
    : '$_lib or $_net is not built (app/tailnet/build.sh linux)';

/// A test of this file: skipped without the build, allowed two reactions (the join,
/// then the exchange).
void _test(String name, Future<void> Function() body) => test(name, body, skip: _skip, timeout: Timeout(joinWait * 2));

Future<TailnetStatus> _until(Tailnet t, bool Function(TailnetStatus) ok) =>
    t.changes().firstWhere(ok).timeout(joinWait);

void main() {
  Process? net;
  Tailnet? t;
  late String box, sock;
  late Directory dir;

  setUpAll(() async {
    HttpOverrides.global = null; // the real network: the other side is a real tailnet
    if (_skip != null) return;
    net = await Process.start(_net, const []);
    net!.stderr.drain<void>();
    final line = await net!.stdout.transform(utf8.decoder).transform(const LineSplitter()).first.timeout(joinWait);
    final j = jsonDecode(line) as Map<String, Object?>;
    box = j['box'] as String;
    dir = await Directory.systemTemp.createTemp('tailnet');
    sock = '${dir.path}/box.sock';
    t = Tailnet.open(_lib);
    expect(
      t!.start(dir: '${dir.path}/state', hostname: 'phone', control: j['control'] as String, socket: sock, target: box),
      0,
      reason: t!.status().error,
    );
    await _until(t!, (s) => s.running && s.socket);
  });

  tearDownAll(() async {
    t?.stop();
    await net?.stdin.close();
    await net?.exitCode;
    if (_skip == null) await dir.delete(recursive: true);
  });

  _test('an HTTP request reaches the box and its reply returns', () async {
    final c = route(HttpClient(), () => box, sock);
    final resp = await (await c.getUrl(Uri.parse('http://$box/echo/dart'))).close();
    expect(await resp.transform(utf8.decoder).join(), '{"path":"/echo/dart"}\n');
    c.close();
    expect(t!.status().targetDial, 'ok');
  });

  _test('a WebSocket echoes through it', () async {
    final c = route(HttpClient(), () => box, sock);
    final ch = IOWebSocketChannel.connect(Uri.parse('ws://$box/ws'), customClient: c);
    ch.sink.add('heard');
    expect(await ch.stream.first.timeout(joinWait), 'heard');
    await ch.sink.close();
    c.close();
  });

  _test('another host takes the ordinary route while the node runs', () async {
    final local = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    local.listen(
      (r) => r.response
        ..write('local')
        ..close(),
    );
    final c = route(HttpClient(), () => box, sock);
    final resp = await (await c.getUrl(Uri.parse('http://127.0.0.1:${local.port}/'))).close();
    expect(await resp.transform(utf8.decoder).join(), 'local');
    c.close();
    await local.close();
  });

  _test('with the node stopped the box address takes the ordinary route', () async {
    // A box the ordinary route reaches: a server on loopback, named as the box.
    final local = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    local.listen(
      (r) => r.response
        ..write('ordinary')
        ..close(),
    );
    final here = '127.0.0.1:${local.port}';
    expect(File(sock).existsSync(), isTrue);
    t!.stop();
    expect(t!.status().state, 'NoState');
    expect(File(sock).existsSync(), isFalse);
    final c = route(HttpClient(), () => here, sock);
    final resp = await (await c.getUrl(Uri.parse('http://$here/'))).close();
    expect(await resp.transform(utf8.decoder).join(), 'ordinary');
    c.close();
    await local.close();
  });
}
