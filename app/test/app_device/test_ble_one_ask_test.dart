// n.app_device D5 and D6 kill tests, on the phone's transport over a stack
// that behaves as universal_ble's Android plugin does (test/support/fake_radio.dart):
// D5: a second connect while one is open leaks a GATT client;
// D6: a link announced before its services are discovered, so the CCC writes
// that follow it fail and the link carries no audio;
// D8: Bluetooth switched off and on leaves the Omi unasked until something
// next calls connect.
import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/device/omi_protocol.dart';
import 'package:plebian/device/transport.dart';
import 'package:universal_ble/universal_ble.dart';

import '../support/fake_radio.dart';

Future<void> settle() => Future<void>.delayed(const Duration(milliseconds: 20));

void main() {
  late FakeRadio radio;
  setUp(() => UniversalBle.setInstance(radio = FakeRadio()));

  test('first a direct connect, then one autoConnect that Android keeps through drops: never two clients', () async {
    final t = BleTransport('AA:BB:CC:DD:EE:FF');
    await t.connect();
    expect(radio.connects, [false]);

    // Out of range: the direct client closes; the link asks once with autoConnect, and
    // every later ask while that one is open waits on it.
    radio.leave();
    await settle();
    final back = t.connect();
    t.connect().ignore();
    t.connect().ignore();
    await settle();
    expect(radio.connects, [false, true]);
    radio.enter();
    await back;

    // Android re-links the open autoConnect client by itself.
    radio.leave();
    await settle();
    t.connect().ignore();
    radio.enter();
    await settle();
    expect(radio.connects, [false, true]);
    expect(radio.leaked, 0);
  });

  test('a link is announced only once its services are discovered; a failed discovery retires it', () async {
    final t = BleTransport('AA:BB:CC:DD:EE:FF');
    final subscribed = <bool>[];
    t.connection.listen((up) async {
      if (!up) return;
      try {
        await t.subscribe(omiService, audioData);
        subscribed.add(true);
      } catch (_) {
        subscribed.add(false);
      }
    });
    radio.failDiscovery = 1;
    await expectLater(t.connect(), throwsA(anything));
    await settle();
    expect(radio.leaked, 0);
    await t.connect();
    await settle();
    expect(subscribed, [true]);
    expect(radio.discoveries, 2);
  });

  test('Bluetooth switched off and on: the Omi is asked for again at once and links', () async {
    final t = BleTransport('AA:BB:CC:DD:EE:FF');
    await t.connect();
    final ups = <bool>[];
    t.connection.listen(ups.add);
    radio.adapterOff();
    await settle();
    radio.adapterOn();
    await settle();
    expect(ups, [false, true]);
    expect(radio.connects, [false, true]);
    expect(radio.leaked, 0);
  });
}
