// The one seam between the phone's radio (or the Omi simulator) and the Omi
// protocol. Everything above it carries raw characteristic bytes only.
//
// Shape after Omi's DeviceTransport
// (app/lib/services/devices/transports/device_transport.dart, MIT License,
// Copyright (c) 2024 Based Hardware Contributors), trimmed to what Plebian uses.
import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:http/http.dart' as http;
import 'package:universal_ble/universal_ble.dart';
import 'package:web_socket_channel/web_socket_channel.dart';

import 'omi_protocol.dart';

abstract class DeviceTransport {
  Future<void> connect();
  Future<void> disconnect();

  /// true on connect, false on loss.
  Stream<bool> get connection;

  /// The CCC write: notifications on [characteristic] start once this completes.
  Future<void> subscribe(String service, String characteristic);

  /// Every notification's raw bytes on [characteristic].
  Stream<List<int>> notifications(String characteristic);
  Future<List<int>> read(String service, String characteristic);

  /// A write request, or with [withoutResponse] a write command (SMP takes only those).
  Future<void> write(String service, String characteristic, List<int> value, {bool withoutResponse = false});

  /// The ATT MTU exchange; returns the MTU the link settled on.
  Future<int> requestMtu(int mtu);
}

/// The Omi simulator (tests/fixtures/omi, `fixture omi`) standing in for the
/// radio: GET /phone/events is a WebSocket whose opening connects and whose
/// frames carry connected, disconnected and notify; reads, writes, CCC
/// subscriptions and the MTU exchange are POSTs. Values are raw bytes as
/// base64, so every byte above this transport is the phone's own code.
class SimTransport implements DeviceTransport {
  SimTransport(this.base, [http.Client? client]) : _c = client ?? http.Client();
  final Uri base;
  final http.Client _c;
  WebSocketChannel? _ws;
  final _state = StreamController<bool>.broadcast();
  final _notify = StreamController<(String, List<int>)>.broadcast();
  bool _linked = false;

  @override
  Stream<bool> get connection => _state.stream;

  /// Resolves once the device is linked: at once while it is, else when it
  /// next comes into range (a radio's connect request waits the same way).
  @override
  Future<void> connect() async {
    if (_linked) return;
    final up = _state.stream.firstWhere((u) => u);
    if (_ws == null) {
      final ws = _ws = WebSocketChannel.connect(base.replace(scheme: base.scheme == 'https' ? 'wss' : 'ws', path: '/phone/events'));
      await ws.ready;
      ws.stream.listen((raw) {
        final m = jsonDecode(raw as String) as Map<String, dynamic>;
        switch (m['op']) {
          case 'connected':
            _linked = true;
            _state.add(true);
          case 'disconnected':
            _linked = false;
            _state.add(false);
          case 'notify':
            _notify.add(((m['char'] as String).toLowerCase(), base64Decode(m['value'] as String)));
        }
      }, onDone: () {
        _ws = null;
        _linked = false;
        _state.add(false);
      });
    }
    await up;
  }

  @override
  Future<void> disconnect() async {
    await _ws?.sink.close();
    _ws = null;
    _linked = false;
  }

  Future<Map<String, dynamic>> _post(String path, Map<String, Object> body) async {
    final r = await _c.post(base.replace(path: path), headers: {'Content-Type': 'application/json'}, body: jsonEncode(body));
    if (r.statusCode != 200) throw StateError('${r.statusCode} ${r.body}');
    return jsonDecode(r.body) as Map<String, dynamic>;
  }

  @override
  Future<void> subscribe(String service, String characteristic) => _post('/phone/subscribe', {'char': characteristic.toLowerCase()});

  @override
  Stream<List<int>> notifications(String characteristic) {
    final c = characteristic.toLowerCase();
    return _notify.stream.where((n) => n.$1 == c).map((n) => n.$2);
  }

  @override
  Future<List<int>> read(String service, String characteristic) async =>
      base64Decode((await _post('/phone/read', {'char': characteristic.toLowerCase()}))['value'] as String? ?? '');

  @override
  Future<void> write(String service, String characteristic, List<int> value, {bool withoutResponse = false}) => _post('/phone/write',
      {'char': characteristic.toLowerCase(), 'value': base64Encode(value), if (withoutResponse) 'without_response': true});

  @override
  Future<int> requestMtu(int mtu) async => ((await _post('/phone/mtu', {'mtu': mtu}))['mtu'] as num?)?.toInt() ?? mtu;
}

/// The Omi over Bluetooth LE on the phone. Like Omi's own link owner
/// (app/android/.../ble/OmiBleForegroundService.kt, connectToDevice), the first
/// ask is a direct connect, made while the pendant is at hand being paired, and
/// every later ask an autoConnect that Android keeps open, linking again each
/// time the Omi comes back in range. Only one ask is ever open: universal_ble
/// replaces a device's GATT client on a second connect without closing the
/// first. A link is up once its services are discovered and its connection
/// priority raised (Omi's onServicesDiscovered); a link whose discovery fails
/// carries nothing and is retired (Omi's DiscoveryFailureRetire.kt).
class BleTransport implements DeviceTransport {
  BleTransport(this.deviceId) {
    _subs = [
      UniversalBle.connectionStream(deviceId).listen(_changed),
      UniversalBle.availabilityStream.listen(_adapter),
    ];
  }
  final String deviceId;
  late final List<StreamSubscription> _subs;
  final _state = StreamController<bool>.broadcast();
  bool _up = false; // linked, services discovered
  bool _open = false; // an ask is with Android
  bool _auto = false; // the last ask was an autoConnect: its client may still be open
  bool _asked = false;
  Completer<void>? _next; // the next link-up, or the open ask failing

  /// Omi pendants advertising the audio service, once the scan and connect
  /// permissions are granted (Android 12+: nearby devices; 11 and below:
  /// location, as Omi's onboarding asks them).
  static Stream<BleDevice> scan() async* {
    await UniversalBle.requestPermissions();
    await UniversalBle.startScan(scanFilter: ScanFilter(withServices: [omiService]));
    yield* UniversalBle.scanStream;
  }

  static Future<void> stopScan() => UniversalBle.stopScan();

  @override
  Stream<bool> get connection => _state.stream;

  @override
  Future<void> connect() {
    if (_up) return Future.value();
    final next = _next ??= Completer<void>();
    if (!_open) _ask();
    return next.future;
  }

  void _ask() {
    final auto = _asked, stale = _auto;
    _open = _asked = true;
    _auto = auto;
    () async {
      // A failed autoConnect ask can leave its client open; close it first.
      if (stale) await UniversalBle.disconnect(deviceId);
      await UniversalBle.connect(deviceId, autoConnect: auto);
    }()
        .catchError((Object e) {
      // The call times out; an autoConnect ask stays with Android past it.
      if (!(auto && e is TimeoutException)) _fail(e);
    });
  }

  void _fail(Object e) {
    _open = false;
    final n = _next;
    _next = null;
    if (n != null && !n.isCompleted) n.completeError(e);
  }

  Future<void> _changed(bool linked) async {
    if (!linked) {
      if (!_auto) _open = false; // a direct ask ends with its link; an autoConnect client stays for Android to re-link
      if (_up) {
        _up = false;
        _state.add(false);
      }
      return;
    }
    try {
      await UniversalBle.discoverServices(deviceId);
    } catch (e) {
      _auto = false;
      _fail(e);
      await UniversalBle.disconnect(deviceId);
      return;
    }
    await UniversalBle.requestConnectionPriority(deviceId, BleConnectionPriority.highPerformance).catchError((_) {});
    _up = true;
    _state.add(true);
    final n = _next;
    _next = null;
    if (n != null && !n.isCompleted) n.complete();
  }

  /// Switching Bluetooth off drops every client, the open ask with it; once it
  /// is back on, an Omi asked for before is asked for again at once (Omi's
  /// bluetoothReceiver), and its link arrives on [connection].
  void _adapter(AvailabilityState s) {
    if (s != AvailabilityState.poweredOn) {
      if (_open) _fail(StateError('Bluetooth is $s'));
    } else if (_asked && !_open && !_up) {
      _ask();
    }
  }

  @override
  Future<void> disconnect() async {
    for (final s in _subs) {
      await s.cancel();
    }
    _fail(StateError('disconnected'));
    _up = false;
    await UniversalBle.disconnect(deviceId);
  }

  @override
  Future<void> subscribe(String service, String characteristic) =>
      UniversalBle.subscribeNotifications(deviceId, service, characteristic);

  @override
  Stream<List<int>> notifications(String characteristic) => UniversalBle.characteristicValueStream(deviceId, characteristic);

  @override
  Future<List<int>> read(String service, String characteristic) =>
      UniversalBle.read(deviceId, service, characteristic);

  @override
  Future<void> write(String service, String characteristic, List<int> value, {bool withoutResponse = false}) =>
      UniversalBle.write(deviceId, service, characteristic, Uint8List.fromList(value), withoutResponse: withoutResponse);

  @override
  Future<int> requestMtu(int mtu) => UniversalBle.requestMtu(deviceId, mtu);
}
