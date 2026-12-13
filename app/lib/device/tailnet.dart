// The app's own tailnet node (G301): app/tailnet's Go library (tsnet, userspace only)
// bound with dart:ffi, and the one choke point that sends Plebian's connections to the
// paired box through it.
//
// The node listens on a unix socket in app-private storage, named after the box's
// tailnet address (<sockets>/<ip:port>), and forwards each connection there to that
// address over the tailnet only. The socket exists only while the node can carry a
// connection there, so the choke point holds no state of its own and cannot disagree
// with the node about the box: a plain-HTTP connection to a tailnet address tries that
// address's socket and, when it is absent or refuses, takes the phone's ordinary route
// only if a VPN on the phone routes the address (the Tailscale app, while a phone still
// has it); otherwise it fails at once, so nothing meant for the tailnet goes out in the
// clear over the phone's own network. Every other connection takes the ordinary route.
import 'dart:async';
import 'dart:convert';
import 'dart:ffi';
import 'dart:io';
import 'dart:isolate';

import 'package:flutter/services.dart';

/// One reading of the node, as the library's status returns it.
class TailnetStatus {
  TailnetStatus(Map<String, Object?> j)
    : state = j['state'] as String? ?? 'NoState',
      login = j['login'] as String?,
      addresses = [for (final a in j['addresses'] as List? ?? const []) a as String],
      keyExpiry = j['key_expiry'] == null ? null : DateTime.parse(j['key_expiry'] as String),
      network = j['network'] as bool? ?? false,
      socket = j['socket'] as bool? ?? false,
      target = j['target'] as String?,
      targetPeer = j['target_peer'] as bool? ?? false,
      targetOnline = j['target_online'] as bool?,
      targetDial = j['target_dial'] as String?,
      error = j['error'] as String?;

  /// The backend's state: NoState, NeedsLogin, Starting, Running, Stopped…
  final String state;

  /// The URL to open when the node wants a login.
  final String? login;
  final List<String> addresses;

  /// Null when the node's key does not expire.
  final DateTime? keyExpiry;

  /// An interface is up / the socket is listening.
  final bool network, socket;
  final String? target;

  /// A peer holds the target's address; control's word on that peer (null when it
  /// gives none); and the last forward's dial: "ok" or its error.
  final bool targetPeer;
  final bool? targetOnline;
  final String? targetDial;

  /// Why the last refused call was refused.
  final String? error;

  bool get running => state == 'Running';
}

typedef _StartC = Int32 Function(Pointer<Uint8>, Pointer<Uint8>, Pointer<Uint8>, Pointer<Uint8>, Pointer<Uint8>);
typedef _Start = int Function(Pointer<Uint8>, Pointer<Uint8>, Pointer<Uint8>, Pointer<Uint8>, Pointer<Uint8>);
typedef _StrC = Int32 Function(Pointer<Uint8>);
typedef _Str = int Function(Pointer<Uint8>);
typedef _VoidC = Int32 Function();
typedef _Void = int Function();
typedef _StatusC = Pointer<Uint8> Function();
typedef _FreeC = Void Function(Pointer<Uint8>);
typedef _Free = void Function(Pointer<Uint8>);
typedef _WaitC = Int64 Function(Int64);
typedef _Wait = int Function(int);
typedef _MallocC = Pointer<Uint8> Function(IntPtr);
typedef _Malloc = Pointer<Uint8> Function(int);

/// What the app asks of the node: [Tailnet] on the phone, a stand-in in widget tests.
abstract interface class Node {
  int start({required String dir, required String hostname, String control, required String sockets, String target});
  int setTarget(String target);
  int setInterfaces(String network);
  int poke();
  int stop();
  TailnetStatus status();
  Stream<TailnetStatus> changes();
}

/// The node, one per process: the foreground service's engine and the UI's engine
/// share the process, and [start] is idempotent.
class Tailnet implements Node {
  /// Opens the library: by name from the APK's native libraries on Android, by [path]
  /// elsewhere (the host tests' linux build).
  Tailnet.open([String? path]) : this._(DynamicLibrary.open(path ?? library), path ?? library);

  /// [Tailnet.open], or null when the library is not there (an APK built without it):
  /// the app then runs with the choke point alone.
  static Tailnet? tryOpen([String? path]) {
    try {
      return Tailnet.open(path);
    } on ArgumentError {
      return null;
    }
  }

  Tailnet._(DynamicLibrary lib, this._path)
    : _start = lib.lookupFunction<_StartC, _Start>('plebian_tailnet_start'),
      _status = lib.lookupFunction<_StatusC, _StatusC>('plebian_tailnet_status'),
      _setTarget = lib.lookupFunction<_StrC, _Str>('plebian_tailnet_set_target'),
      _setInterfaces = lib.lookupFunction<_StrC, _Str>('plebian_tailnet_set_interfaces'),
      _poke = lib.lookupFunction<_VoidC, _Void>('plebian_tailnet_poke'),
      _stop = lib.lookupFunction<_VoidC, _Void>('plebian_tailnet_stop'),
      _free = lib.lookupFunction<_FreeC, _Free>('plebian_tailnet_free');

  /// The library's file name, as app/tailnet/build.sh writes it into jniLibs.
  static const library = 'libplebian_tailnet.so';

  final String _path;
  final _Start _start;
  final _StatusC _status;
  final _Str _setTarget, _setInterfaces;
  final _Void _poke, _stop;
  final _Free _free;

  // The C library's malloc and free, as package:ffi's malloc reaches them.
  static final _libc = DynamicLibrary.process();
  static final _malloc = _libc.lookupFunction<_MallocC, _Malloc>('malloc');
  static final _cfree = _libc.lookupFunction<_FreeC, _Free>('free');

  static Pointer<Uint8> _c(String s) {
    final b = utf8.encode(s);
    final p = _malloc(b.length + 1);
    p.asTypedList(b.length + 1)
      ..setAll(0, b)
      ..[b.length] = 0;
    return p;
  }

  static int _with(List<String> args, int Function(List<Pointer<Uint8>>) f) {
    final ps = [for (final a in args) _c(a)];
    try {
      return f(ps);
    } finally {
      ps.forEach(_cfree);
    }
  }

  /// Joins, or rejoins from the state in [dir]; returns at once. 0 when done, -1 when
  /// refused ([status]'s error says why). [control] empty is Tailscale's control server;
  /// [sockets] is the directory the node's socket goes in (the choke point's);
  /// [target] is the paired box's tailnet `ip:port`, empty until paired.
  @override
  int start({
    required String dir,
    required String hostname,
    String control = '',
    required String sockets,
    String target = '',
  }) => _with([dir, hostname, control, sockets, target], (p) => _start(p[0], p[1], p[2], p[3], p[4]));

  @override
  int setTarget(String target) => _with([target], (p) => _setTarget(p[0]));

  /// The phone's interfaces, default network interface and gateway as JSON
  /// (`{"interfaces":[{"name","index","mtu","up","loopback","p2p","multicast","addrs":["ip/bits"]}],
  /// "default","gateway"}`), as the Kotlin side reads them. An entry the node cannot
  /// read is left out (-1, and [status]'s error names it); the rest is taken.
  @override
  int setInterfaces(String network) => _with([network], (p) => _setInterfaces(p[0]));

  /// The network may have changed: the node re-reads the interfaces and, if they
  /// differ, rebinds and re-STUNs.
  @override
  int poke() => _poke();

  @override
  int stop() => _stop();

  @override
  TailnetStatus status() {
    final p = _status();
    try {
      var n = 0;
      while (p[n] != 0) {
        n++;
      }
      return TailnetStatus(jsonDecode(utf8.decode(p.asTypedList(n))) as Map<String, Object?>);
    } finally {
      _free(p);
    }
  }

  /// The status now and at every change after, with no timer.
  @override
  Stream<TailnetStatus> changes() {
    final bumps = _bumps(_path);
    StreamSubscription<void>? sub;
    late final StreamController<TailnetStatus> out;
    out = StreamController<TailnetStatus>(
      onListen: () {
        sub = bumps.listen((_) => out.add(status()));
        out.add(status());
      },
      onCancel: () => sub?.cancel(),
    );
    return out.stream;
  }

  // One waiter per process, however many listen: a helper isolate blocked in the
  // library's wait, started with the first listener and kept for the process's life. An
  // isolate blocked in native code cannot be killed until its call returns, so one per
  // listener would leave an isolate and its thread behind each time, each holding one
  // of the VM's places for isolates running at once.
  static Stream<void>? _waiter;

  /// How many waiters this process has started (one at most).
  static int waiters = 0;
  static Stream<void> _bumps(String path) => _waiter ??= () {
    waiters++;
    final port = ReceivePort();
    Isolate.spawn(_waitLoop, (port.sendPort, path));
    return port.asBroadcastStream();
  }();

  static void _waitLoop((SendPort, String) a) {
    final wait = DynamicLibrary.open(a.$2).lookupFunction<_WaitC, _Wait>('plebian_tailnet_wait');
    var seen = 0;
    for (;;) {
      seen = wait(seen);
      a.$1.send(seen);
    }
  }
}

/// Whether [a] is in Tailscale's own address ranges, 100.64.0.0/10 and
/// fd7a:115c:a1e0::/48 (tailscale.com net/tsaddr CGNATRange and TailscaleULARange).
bool tailnetAddress(InternetAddress a) => _covers(const ['100.64.0.0/10', 'fd7a:115c:a1e0::/48'], a);

/// Whether one of [prefixes] (`ip/bits`) covers [a].
bool _covers(Iterable<String> prefixes, InternetAddress a) {
  for (final p in prefixes) {
    final i = p.indexOf('/');
    final net = i < 0 ? null : InternetAddress.tryParse(p.substring(0, i));
    final bits = i < 0 ? null : int.tryParse(p.substring(i + 1));
    if (net == null || bits == null || net.type != a.type || bits > net.rawAddress.length * 8) continue;
    final x = net.rawAddress, y = a.rawAddress;
    var same = true;
    for (var b = 0; same && b < bits; b++) {
      same = (x[b >> 3] ^ y[b >> 3]) & (0x80 >> (b & 7)) == 0;
    }
    if (same) return true;
  }
  return false;
}

/// Sets [client]'s connectionFactory so a plain-HTTP connection to a tailnet address
/// goes through the node's socket for that address in [sockets] when it listens. When
/// it is absent or refuses, the connection takes the ordinary route only if one of
/// [vpn]'s routes (the phone's VPNs', as `ip/bits`) covers the address, and otherwise
/// fails at once. Every other connection takes the ordinary route ([ordinary]: the
/// platform's; tests point it elsewhere). The box speaks plain HTTP on the tailnet
/// (WireGuard encrypts the path), so no TLS is involved on the socket.
HttpClient route(
  HttpClient client,
  String sockets,
  List<String> Function() vpn, {
  Future<ConnectionTask<Socket>> Function(Uri) ordinary = _ordinary,
}) {
  // No proxy: an http_proxy in the environment would carry a tailnet request, and its
  // bearer token, to the proxy in the clear (HttpClient's default findProxy reads it).
  client.findProxy = (_) => 'DIRECT';
  client.connectionFactory = (uri, _, _) {
    // A WebSocket's URL without a port reaches the factory with port 0 (dart:_http
    // rebuilds ws:// as http:// carrying ws's port, 0); HttpClient itself reads 0 as the
    // scheme's port.
    if (uri.port == 0) uri = uri.replace(port: uri.isScheme('https') ? 443 : 80);
    final a = InternetAddress.tryParse(uri.host);
    if (a == null || !uri.isScheme('http') || !tailnetAddress(a)) return ordinary(uri);
    return _viaNode(uri, a, sockets, () => _covers(vpn(), a) ? ordinary(uri) : _noRoute(a, uri.port));
  };
  return client;
}

/// [route] for every HttpClient the app makes (HttpOverrides.global): REST through
/// package:http's IOClient, the events and live-audio sockets, pairing.
class TailnetOverrides extends HttpOverrides {
  TailnetOverrides(this.sockets);

  /// The directory the node's socket is in ([Tailnet.start]'s sockets).
  final String sockets;

  /// The phone's VPNs' routes as `ip/bits`, from the network reports.
  List<String> vpn = const [];

  @override
  HttpClient createHttpClient(SecurityContext? context) => route(super.createHttpClient(context), sockets, () => vpn);
}

/// Follows the phone's network as the Kotlin side reports it (TailnetNetwork.kt): the
/// current one at once, then every change of the default network. Each report gives
/// [overrides] the VPNs' routes, and [node] (when the library is there) the interfaces,
/// followed by a poke.
StreamSubscription<void> followNetwork(TailnetOverrides overrides, Node? node) =>
    const EventChannel('org.plebian.app/network').receiveBroadcastStream().listen((network) {
      final s = network as String;
      overrides.vpn = [for (final r in (jsonDecode(s) as Map<String, Object?>)['vpn'] as List? ?? const []) r as String];
      node
        ?..setInterfaces(s)
        ..poke();
    });

// shortcut: https here takes the default SecurityContext and no bad-certificate
// callback, because connectionFactory does not carry the client's; the app makes no
// https connection through HttpClient. Upgrade when it does.
Future<ConnectionTask<Socket>> _ordinary(Uri uri) =>
    uri.isScheme('https') ? SecureSocket.startConnect(uri.host, uri.port) : Socket.startConnect(uri.host, uri.port);

Future<ConnectionTask<Socket>> _noRoute(InternetAddress a, int port) =>
    Future.error(SocketException('no route over the tailnet or a VPN', address: a, port: port));

// The socket is named as Go's netip writes ip:port. shortcut: an IPv6 address must be
// written in its canonical form to find it; the box's pairing link names its IPv4
// address. Upgrade if a link ever carries IPv6.
Future<ConnectionTask<Socket>> _viaNode(
  Uri uri,
  InternetAddress a,
  String sockets,
  Future<ConnectionTask<Socket>> Function() otherwise,
) async {
  final name = a.type == InternetAddressType.IPv6 ? '[${a.address}]:${uri.port}' : '${a.address}:${uri.port}';
  final ConnectionTask<Socket> task;
  try {
    task = await Socket.startConnect(InternetAddress('$sockets/$name', type: InternetAddressType.unix), 0);
  } on SocketException {
    return otherwise();
  }
  ConnectionTask<Socket>? fallback;
  final s = task.socket.catchError((Object _) async => (fallback = await otherwise()).socket);
  return ConnectionTask.fromSocket(s, () {
    task.cancel();
    fallback?.cancel();
  });
}
