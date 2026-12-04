// An Omi in memory behind the device seam: tests push raw characteristic
// bytes in and read what the phone wrote. Everything above it is app code.
import 'dart:async';

import 'package:plebian/device/omi_protocol.dart';
import 'package:plebian/device/smp.dart';
import 'package:plebian/device/transport.dart';

class MemTransport implements DeviceTransport {
  MemTransport({this.firmware = '3.0.20', this.codec = codecOpus, this.battery = 80, this.model = 'Omi CV 1'});
  String firmware, model;

  /// The MTU the device side takes (omi.conf CONFIG_BT_L2CAP_TX_MTU).
  int deviceMtu = 498;

  /// Answers SMP write commands (an Omi's mcumgr server: mem_smp.dart).
  void Function(List<int> value)? onSmp;
  int codec, battery;

  /// The charging status byte the Omi serves; null: a firmware without the characteristic.
  int? charging;

  /// A subscribe to the charging status is answered with it at once, inside the link's setup
  /// (omi@2fd0a9d transport.c charging_status_ccc_config_changed_handler); false: a subscribe
  /// the Omi does not answer.
  bool chargingOnSubscribe = true;
  int deviceClockS = 0;
  final writes = <(String, List<int>)>[];
  final _state = StreamController<bool>.broadcast();
  final _notify = StreamController<(String, List<int>)>.broadcast();

  /// Answers a write on the storage data characteristic with notifications.
  void Function(List<int> cmd)? onStorage;
  List<int> storageList = const [];

  /// Every event in order across writes and the test's own markers.
  final log = <String>[];

  @override
  Stream<bool> get connection => _state.stream;

  /// In range: a connect links at once. Out of range it waits, as a radio's
  /// connect request does, until [setConnected] brings the Omi back.
  bool inRange = true;
  int connects = 0;

  /// Connects that fail outright first, as a direct connect to an Omi out of range does.
  int refuse = 0;

  void setConnected(bool up) {
    inRange = up;
    _state.add(up);
  }

  @override
  Future<void> connect() async {
    connects++;
    if (refuse > 0) {
      refuse--;
      throw StateError('no link');
    }
    if (!inRange) await _state.stream.firstWhere((up) => up);
  }

  @override
  Future<void> disconnect() async => _state.add(false);

  final subscribed = <String>[];

  @override
  Future<void> subscribe(String service, String characteristic) async {
    subscribed.add(characteristic);
    if (characteristic == chargingStatus && charging != null && chargingOnSubscribe) notify(chargingStatus, [charging!]);
  }

  @override
  Stream<List<int>> notifications(String characteristic) =>
      _notify.stream.where((n) => n.$1 == characteristic).map((n) => n.$2);

  void notify(String characteristic, List<int> value) => _notify.add((characteristic, value));

  /// Awaited before each read answers: a test holds a link's setup partway with it.
  Future<void> Function(String characteristic)? beforeRead;

  @override
  Future<List<int>> read(String service, String c) async {
    await beforeRead?.call(c);
    return _read(c);
  }

  List<int> _read(String c) => switch (c) {
        firmwareRevision => firmware.codeUnits,
        modelNumber => model.codeUnits,
        audioCodec => [codec],
        batteryLevel => [battery],
        chargingStatus when charging != null => [charging!],
        timeRead => u32le(deviceClockS),
        storageControl => storageList,
        _ => throw StateError('no characteristic $c'),
      };

  @override
  Future<void> write(String service, String c, List<int> value, {bool withoutResponse = false}) async {
    writes.add((c, List.of(value)));
    if (c == smpChar) {
      if (!withoutResponse) throw StateError('the SMP characteristic takes write commands only');
      onSmp?.call(value);
      return;
    }
    if (c == timeWrite) deviceClockS = readU32le(value);
    if (c == storageData) {
      log.add('device write ${value.first}');
      scheduleMicrotask(() => onStorage?.call(value));
    }
  }

  @override
  Future<int> requestMtu(int mtu) async => mtu < deviceMtu ? mtu : deviceMtu;

  List<List<int>> writesTo(String c) => [for (final w in writes) if (w.$1 == c) w.$2];
}

/// Splits [frames] into `[packet u16 LE][index][payload]` notifications for
/// an ATT MTU of [mtu] (payload = mtu - 3 ATT - 3 header), as the firmware
/// pusher does, numbering packets from [first] (wrapping at 2^16).
List<List<int>> fragment(List<List<int>> frames, {required int mtu, int first = 0}) {
  final out = <List<int>>[];
  var packet = first;
  final size = mtu - 6;
  for (final f in frames) {
    var index = 0;
    for (var o = 0; o < f.length; o += size) {
      final end = o + size < f.length ? o + size : f.length;
      out.add([packet & 0xFF, (packet >> 8) & 0xFF, index, ...f.sublist(o, end)]);
      packet = (packet + 1) & 0xFFFF;
      index++;
    }
  }
  return out;
}
