// The app's tailnet node through dart:ffi and the choke point (lib/device/tailnet.dart),
// on a tailnet of the test's own: app/tailnet/cmd/testnet runs tailscale.com's test
// control server, a DERP relay with STUN on loopback and a stand-in box serving HTTP on
// port 80 of its tailnet address. The node joins it, and a real HTTP request and a
// WebSocket echo reach the box through dart:io's HttpClient with the choke point's
// connectionFactory. A tailnet address the node does not carry takes the ordinary
// route only where a VPN routes it, and fails at once otherwise.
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
  late String box, socks;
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
    socks = '${dir.path}/sockets';
    t = Tailnet.open(_lib);
    expect(
      t!.start(dir: '${dir.path}/state', hostname: 'phone', control: j['control'] as String, sockets: socks, target: box),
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

  test('without the library the app runs on the choke point alone', () {
    expect(Tailnet.tryOpen('${Directory.systemTemp.path}/absent/${Tailnet.library}'), isNull);
  });

  /// A server on loopback standing in for whatever the ordinary route reaches, and an
  /// ordinary route that goes there and counts its uses.
  Future<(HttpServer, List<Uri>, Future<ConnectionTask<Socket>> Function(Uri))> elsewhere(String reply) async {
    final local = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    local.listen(
      (r) => r.response
        ..write(reply)
        ..close(),
    );
    final used = <Uri>[];
    return (
      local,
      used,
      (Uri u) {
        used.add(u);
        return Socket.startConnect(InternetAddress.loopbackIPv4, local.port);
      },
    );
  }

  Future<String> fetch(HttpClient c, String url) async =>
      (await (await c.getUrl(Uri.parse(url))).close()).transform(utf8.decoder).join();

  _test('an HTTP request reaches the box and its reply returns', () async {
    final c = route(HttpClient(), socks, () => const []);
    expect(await fetch(c, 'http://$box/echo/dart'), '{"path":"/echo/dart"}\n');
    c.close();
    expect(t!.status().targetDial, 'ok');
  });

  _test('a WebSocket echoes through it', () async {
    final c = route(HttpClient(), socks, () => const []);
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
    final c = route(HttpClient(), socks, () => const []);
    expect(await fetch(c, 'http://127.0.0.1:${local.port}/'), 'local');
    c.close();
    await local.close();
  });

  _test('a tailnet address the node does not carry: the ordinary route only where a VPN routes it', () async {
    // 100.100.100.100:80 has a socket file that refuses (left by a process that died);
    // 100.100.100.101:80 has none.
    File('$socks/100.100.100.100:80').writeAsStringSync('');
    final (local, used, ordinary) = await elsewhere('ordinary');
    for (final addr in ['100.100.100.100:80', '100.100.100.101:80']) {
      final was = used.length;
      final none = route(HttpClient(), socks, () => const ['192.168.0.0/16', 'fd00::/8'], ordinary: ordinary);
      await expectLater(fetch(none, 'http://$addr/'), throwsA(isA<SocketException>()), reason: addr);
      expect(used.length, was, reason: '$addr went the ordinary route with no VPN routing it');
      none.close();
      final vpn = route(HttpClient(), socks, () => const ['100.64.0.0/10'], ordinary: ordinary);
      expect(await fetch(vpn, 'http://$addr/'), 'ordinary', reason: addr);
      vpn.close();
    }
    expect(used, hasLength(2));
    await local.close();
  });

  _test('one waiter however many listen: no isolate thread left per subscription', () async {
    // The Dart VM's pool threads, which run isolates (named DartWorker); the Go
    // runtime's own threads come and go with its scheduler and are not counted.
    int threads() => Directory(
      '/proc/self/task',
    ).listSync().where((d) => File('${d.path}/comm').readAsStringSync().trim() == 'DartWorker').length;
    const n = 20; // per round: two rounds are the 40 subscribe-and-cancel cycles the leak was measured over
    Future<void> round() async {
      for (var i = 0; i < n; i++) {
        final sub = t!.changes().listen((_) {});
        t!.setTarget(box); // a change for the waiter to report
        await t!.changes().first;
        await sub.cancel();
      }
    }

    // One subscription first, so the VM's own pool has served this path once; with a
    // waiter per listener every later one would add a thread (up to the VM's limit on
    // isolates running at once).
    final warm = t!.changes().listen((_) {});
    t!.setTarget(box);
    await t!.changes().first;
    await warm.cancel();
    final before = threads();
    await round();
    await round();
    expect(threads(), lessThanOrEqualTo(before), reason: 'threads after ${2 * n} subscriptions');
  });

  _test('with the node stopped the box address fails at once without a VPN', () async {
    expect(File('$socks/$box').existsSync(), isTrue);
    t!.stop();
    expect(t!.status().state, 'NoState');
    expect(File('$socks/$box').existsSync(), isFalse);
    final (local, used, ordinary) = await elsewhere('ordinary');
    final c = route(HttpClient(), socks, () => const [], ordinary: ordinary);
    await expectLater(fetch(c, 'http://$box/echo/x'), throwsA(isA<SocketException>()));
    expect(used, isEmpty);
    c.close();
    await local.close();
  });
}
