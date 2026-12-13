// The app's own tailnet node (G301): app/tailnet's Go library (tsnet, userspace only)
// bound with dart:ffi, and the one choke point that sends Plebian's connections to the
// paired box through it.
//
// The node listens on a unix socket in app-private storage and forwards each
// connection there to the box's tailnet address. The socket exists only while the
// node can carry a connection (Running, a network, a target), so the choke point needs
// no state of its own: a connection to the box tries the socket and, when it is absent
// or refuses, takes the phone's ordinary route (the Tailscale app, while a phone still
// has it). Nothing else on the phone is routed.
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

  /// Control's word on the box's peer (null when no peer holds the target's address),
  /// and the last forward's dial: "ok" or its error.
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

/// The node, one per process: the foreground service's engine and the UI's engine
/// share the process, and [start] is idempotent.
class Tailnet {
  /// Opens the library: by name from the APK's native libraries on Android, by [path]
  /// elsewhere (the host tests' linux build).
  Tailnet.open([String? path]) : this._(DynamicLibrary.open(path ?? library), path ?? library);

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
  /// [target] is the paired box's tailnet `ip:port`, empty until paired.
  int start({
    required String dir,
    required String hostname,
    String control = '',
    required String socket,
    String target = '',
  }) => _with([dir, hostname, control, socket, target], (p) => _start(p[0], p[1], p[2], p[3], p[4]));

  int setTarget(String target) => _with([target], (p) => _setTarget(p[0]));

  /// The phone's interfaces, default network interface and gateway as JSON
  /// (`{"interfaces":[{"name","index","mtu","up","loopback","p2p","multicast","addrs":["ip/bits"]}],
  /// "default","gateway"}`), as the Kotlin side reads them.
  int setInterfaces(String network) => _with([network], (p) => _setInterfaces(p[0]));

  /// Follows the phone's network as the Kotlin side reports it (TailnetNetwork.kt): the
  /// current one at once, then every change of the default network, each handed to the
  /// node and followed by a poke.
  StreamSubscription<void> followNetwork() =>
      const EventChannel('org.plebian.app/network').receiveBroadcastStream().listen((network) {
        setInterfaces(network as String);
        poke();
      });

  /// The network changed: the node re-reads the interfaces, rebinds and re-STUNs.
  int poke() => _poke();

  int stop() => _stop();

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

  /// The status now and at every change after, with no timer: a helper isolate blocks
  /// in the library's wait until anything status reports may have changed.
  Stream<TailnetStatus> changes() {
    late StreamController<TailnetStatus> out;
    final port = ReceivePort();
    Isolate? iso;
    out = StreamController<TailnetStatus>(
      onListen: () async {
        out.add(status());
        port.listen((_) {
          if (!out.isClosed) out.add(status());
        });
        iso = await Isolate.spawn(_waitLoop, (port.sendPort, _path));
      },
      onCancel: () {
        // An isolate blocked in native code ends when its wait returns.
        iso?.kill();
        port.close();
      },
    );
    return out.stream;
  }

  static void _waitLoop((SendPort, String) a) {
    final wait = DynamicLibrary.open(a.$2).lookupFunction<_WaitC, _Wait>('plebian_tailnet_wait');
    var seen = 0;
    for (;;) {
      seen = wait(seen);
      a.$1.send(seen);
    }
  }
}

/// Sets [client]'s connectionFactory so a connection to the paired box ([box] returns
/// its `host:port`, or null before pairing) goes through the node's unix socket at
/// [socket] when it listens, and to the ordinary route when it is absent or refuses.
/// Every other connection takes the ordinary route. The box speaks plain HTTP on the
/// tailnet (WireGuard encrypts the path), so no TLS is involved on the socket.
HttpClient route(HttpClient client, String? Function() box, String socket) {
  client.connectionFactory = (uri, proxyHost, proxyPort) {
    if (proxyHost != null) return Socket.startConnect(proxyHost, proxyPort!);
    final b = box();
    final to = b == null ? null : Uri.tryParse('http://$b');
    if (to != null && uri.isScheme('http') && uri.host == to.host && uri.port == to.port) {
      return _viaNode(uri, socket);
    }
    return _ordinary(uri);
  };
  return client;
}

/// [route] for every HttpClient the app makes (HttpOverrides.global): REST through
/// package:http's IOClient, the events and live-audio sockets, pairing.
class TailnetOverrides extends HttpOverrides {
  TailnetOverrides(this.socket);

  final String socket;

  /// The paired box's `host:port`; null routes everything the ordinary way.
  String? box;

  @override
  HttpClient createHttpClient(SecurityContext? context) => route(super.createHttpClient(context), () => box, socket);
}

// shortcut: https here takes the default SecurityContext and no bad-certificate
// callback, because connectionFactory does not carry the client's; the app makes no
// https connection through HttpClient. Upgrade when it does.
Future<ConnectionTask<Socket>> _ordinary(Uri uri) =>
    uri.isScheme('https') ? SecureSocket.startConnect(uri.host, uri.port) : Socket.startConnect(uri.host, uri.port);

Future<ConnectionTask<Socket>> _viaNode(Uri uri, String socket) async {
  final ConnectionTask<Socket> task;
  try {
    task = await Socket.startConnect(InternetAddress(socket, type: InternetAddressType.unix), 0);
  } on SocketException {
    return _ordinary(uri);
  }
  ConnectionTask<Socket>? fallback;
  final s = task.socket.catchError((Object _) async => (fallback = await _ordinary(uri)).socket);
  return ConnectionTask.fromSocket(s, () {
    task.cancel();
    fallback?.cancel();
  });
}
