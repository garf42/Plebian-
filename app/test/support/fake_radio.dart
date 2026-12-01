// The phone's Bluetooth stack below universal_ble, as universal_ble 3.3.0's
// Android plugin drives it (UniversalBlePlugin.kt, GattRegistry.kt): one GATT
// client registered per device, a second connect replaces the first without
// closing it, a direct client closes when its link drops, an autoConnect
// client stays open and links again whenever the device is back in range, and
// a characteristic exists only once services are discovered on the link.
import 'dart:typed_data';

import 'package:universal_ble/universal_ble.dart';

class FakeRadio extends UniversalBlePlatform {
  final connects = <bool>[]; // autoConnect of every connect call
  int leaked = 0; // clients replaced while still open
  int discoveries = 0;
  bool _client = false, _auto = false, _linked = false, _discovered = false;
  bool inRange = true;
  int failDiscovery = 0;
  final notifiable = <String>[];

  /// The device comes in range: an open client links, as Android does.
  void enter() {
    inRange = true;
    if (_client && !_linked) _link();
  }

  /// The device leaves range: the link drops; a direct client closes.
  void leave() {
    inRange = false;
    if (!_linked) return;
    _linked = _discovered = false;
    if (!_auto) _client = false;
    updateConnection(_id, false);
  }

  /// Bluetooth switched off: the stack drops the link and every client.
  void adapterOff() {
    _client = _auto = false;
    if (_linked) {
      _linked = _discovered = false;
      updateConnection(_id, false);
    }
    updateAvailability(AvailabilityState.poweredOff);
  }

  void adapterOn() => updateAvailability(AvailabilityState.poweredOn);

  late String _id;

  void _link() {
    _linked = true;
    updateConnection(_id, true);
  }

  @override
  Future<void> connect(String deviceId, {Duration? connectionTimeout, bool autoConnect = false, ConnectionPlatformConfig? platformConfig}) async {
    _id = deviceId;
    connects.add(autoConnect);
    if (_client && !_linked) leaked++;
    _client = true;
    _auto = autoConnect;
    if (inRange) Future<void>.microtask(_link);
  }

  @override
  Future<void> disconnect(String deviceId) async {
    _client = _auto = _linked = _discovered = false;
    Future<void>.microtask(() => updateConnection(deviceId, false));
  }

  @override
  Future<List<BleService>> discoverServices(String deviceId, bool withDescriptors, {DiscoverServicesPlatformConfig? platformConfig}) async {
    discoveries++;
    if (failDiscovery > 0) {
      failDiscovery--;
      throw StateError('GATT 129');
    }
    _discovered = true;
    return [];
  }

  @override
  Future<void> requestConnectionPriority(String deviceId, BleConnectionPriority priority) async {}

  @override
  Future<void> setNotifiable(String deviceId, String service, String characteristic, BleInputProperty bleInputProperty) async {
    if (!_linked || !_discovered) throw StateError('characteristic $characteristic not found');
    notifiable.add(characteristic);
  }

  @override
  Future<BleConnectionState> getConnectionState(String deviceId) async =>
      _linked ? BleConnectionState.connected : BleConnectionState.disconnected;

  @override
  Future<AvailabilityState> getBluetoothAvailabilityState() async => AvailabilityState.poweredOn;

  @override
  Future<Uint8List> readValue(String deviceId, String service, String characteristic, {Duration? timeout}) async => Uint8List(0);

  @override
  dynamic noSuchMethod(Invocation invocation) => throw UnimplementedError('${invocation.memberName}');
}
