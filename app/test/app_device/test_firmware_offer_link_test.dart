// n.firmware's offer as the app holds it: made on one link, for the Omi attached then and the
// bootloaders the package names, and installable only while that link stands and the
// bootloader it measured is one of them (Omi's app does the same across its own awaits:
// Omi_CV1_v3.0.26 app/lib/services/devices/firmware_device_session.dart isCurrent).
import 'dart:async';
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/api.dart';
import 'package:plebian/link.dart';

import '../support/fakes.dart';
import '../support/mem_smp.dart';
import '../support/mem_transport.dart';

/// A server whose GET /v1/firmware waits on [gate] when one is set, as a slow server would.
class GateApi extends FakeApi {
  Completer<void>? gate;
  @override
  Future<dynamic> get(String path, [Map<String, String>? query]) async {
    if (path == '/v1/firmware' && gate != null) {
      final g = gate!;
      gate = null;
      await g.future;
    }
    return super.get(path, query);
  }

  /// Set, the next image download waits on it, as a slow server's would.
  Completer<void>? bytesGate;
  @override
  Future<Uint8List> bytes(String path) async {
    final g = bytesGate;
    bytesGate = null;
    if (g != null) await g.future;
    return super.bytes(path);
  }
}

final _package = signedImage('3.0.24', List.generate(10000, (i) => i * 7 & 0xFF));
final _stock = signedImage('3.0.24', List.generate(9000, (i) => i * 3 & 0xFF)).$2;

GateApi _api() => GateApi()
  ..routes['GET /v1/firmware'] = MemSmp.meta('3.0.24', _package.$2, _package.$1.length)
  ..blobs['/v1/firmware/images/0'] = _package.$1;

/// An Omi on 3.0.24 (the package's revision) not yet running it, serving [boot].
(MemTransport, MemSmp) _omi([List<int>? boot]) {
  final t = MemTransport(firmware: '3.0.24')
    ..onStorage = (_) {}
    ..boot = boot ?? bootIdentity(buildBootSha256);
  return (t, MemSmp(t, running: _stock, runningVersion: '3.0.24'));
}

Link _link(Api api) => Link(api: api, dir: Directory.systemTemp.createTempSync('plebian'), notifier: FakeNotifier());

Future<void> _settle() => Future<void>.delayed(const Duration(milliseconds: 20));

Iterable<String> _uploads(MemSmp smp) => smp.asked.where((a) => a.startsWith('upload'));

void main() {
  // n.app_device D15 kill test. MemTransport keeps answering the first Omi after the app lets it
  // go, so the guard seen here is the app's own, not a radio failing a read on a dropped link.
  test('a check begun for one Omi offers nothing to another attached and linked before it answers', () async {
    final api = _api();
    final (a, _) = _omi();
    final link = _link(api);
    await link.attachOmi(a);
    await _settle();
    final held = api.gate = Completer<void>();
    final stale = link.checkFirmware(); // A's, held at the server
    final (b, bsmp) = _omi(bootIdentity('ab' * 32));
    await link.attachOmi(b);
    await _settle();
    expect(link.omiConnected, isTrue);
    expect(link.omi!.bootloader, 'ab' * 32);
    held.complete();
    await stale;
    expect(link.firmware, isNull, reason: "A's answer is not B's offer");
    bsmp.asked.clear();
    await link.installFirmware();
    expect(_uploads(bsmp), isEmpty, reason: 'nothing goes up to an Omi on a loader the package does not name');
  });

  // n.app_device D14 kill test.
  test("another Omi attached on an approved loader has no offer until its own link's check answers", () async {
    final api = _api();
    final (a, _) = _omi();
    final link = _link(api);
    await link.attachOmi(a);
    await link.checkFirmware();
    expect(link.firmware, isNotNull);
    final held = api.gate = Completer<void>(); // B's link's check, held at the server
    final (b, bsmp) = _omi(bootIdentity(approvedBootSha256[1]));
    await link.attachOmi(b);
    await _settle();
    expect(link.omiConnected, isTrue);
    expect(link.firmware, isNull, reason: "A's offer is not B's");
    await link.installFirmware();
    expect(_uploads(bsmp), isEmpty);
    held.complete();
    await link.changed.firstWhere((_) => link.firmware != null).timeout(const Duration(seconds: 5));
  });

  // n.app_device D21 kill test.
  test("a check's answer for a link gone since does not replace the present link's offer", () async {
    final api = _api();
    final (a, _) = _omi(bootIdentity(approvedBootSha256[1]));
    final link = _link(api);
    await link.attachOmi(a);
    await _settle();
    final held = api.gate = Completer<void>();
    final stale = link.checkFirmware(); // A's, held at the server
    final (b, _) = _omi();
    final mine = link.attachOmi(b);
    await link.changed.firstWhere((_) => link.firmware != null).timeout(const Duration(seconds: 5));
    await mine;
    held.complete();
    await stale;
    expect(link.firmware, isNotNull, reason: "B's own offer stands");
  });

  // n.app_device D16 kill test.
  test("a drop withdraws the offer; the next link has none until its own check answers", () async {
    final api = _api();
    final (a, smp) = _omi();
    final link = _link(api);
    await link.attachOmi(a);
    await link.checkFirmware();
    expect(link.firmware, isNotNull);
    api.down = true; // no answer from the server to redraw the page: the drop itself must
    final told = link.changed.first;
    a.setConnected(false);
    await told.timeout(const Duration(seconds: 1), onTimeout: () => fail('the drop told no one, so the card stays drawn'));
    api.down = false;
    await _settle();
    expect(link.omiConnected, isFalse);
    expect(link.firmware, isNull, reason: 'the offer was made on the link that dropped');

    // The same loader on the next link: none until this link's own check answers, then its offer.
    final held = api.gate = Completer<void>();
    a.setConnected(true);
    await link.changed.firstWhere((_) => link.omiConnected);
    await _settle();
    expect(link.firmware, isNull, reason: "the new link's check has not answered");
    smp.asked.clear();
    await link.installFirmware();
    expect(_uploads(smp), isEmpty);
    held.complete();
    await link.changed.firstWhere((_) => link.firmware != null).timeout(const Duration(seconds: 5));
    expect(link.firmware?.version, '3.0.24', reason: "this link's own offer");

    // A link measuring no bootloader: none, and nothing goes up.
    a.setConnected(false);
    await _settle();
    a.boot = bootIdentity(buildBootSha256, status: 4);
    a.setConnected(true);
    await link.changed.firstWhere((_) => link.omiConnected);
    await _settle();
    expect(link.omi!.bootloader, isNull);
    expect(link.firmware, isNull, reason: 'this link measured no bootloader');
    smp.asked.clear();
    await link.installFirmware();
    expect(_uploads(smp), isEmpty, reason: 'nothing goes up to an Omi whose loader is unknown');
  });

  // n.app_device D17 kill test.
  test("the install checks the link's measured bootloader against the offer's list as it starts", () async {
    final (a, smp) = _omi();
    final link = _link(_api());
    await link.attachOmi(a);
    await link.checkFirmware();
    expect(link.firmware, isNotNull);
    link.omi!.bootloader = 'ab' * 32;
    smp.asked.clear();
    await link.installFirmware();
    expect(smp.asked, isEmpty, reason: 'a loader the offer does not name');
    link.omi!.bootloader = null;
    await link.installFirmware();
    expect(smp.asked, isEmpty, reason: 'an unknown loader');
  });

  // n.app_device D22 kill test: the images take time to come, and the link the offer was made on
  // can drop and another come up meanwhile, measuring anew.
  for (final (name, boot) in [
    ('no bootloader', bootIdentity(buildBootSha256, status: 4)),
    ('one the offer does not name', bootIdentity('ab' * 32)),
  ]) {
    test('nothing goes up when the link drops while the images come and the next measures $name', () async {
      final api = _api();
      final (a, smp) = _omi();
      final link = _link(api);
      await link.attachOmi(a);
      await link.checkFirmware();
      expect(link.firmware, isNotNull);
      final held = api.bytesGate = Completer<void>();
      smp.asked.clear();
      final installed = link.installFirmware();
      await _settle();
      a.setConnected(false);
      await _settle();
      a.boot = boot;
      a.setConnected(true);
      await link.changed.firstWhere((_) => link.omiConnected);
      await _settle();
      held.complete();
      await installed.timeout(const Duration(seconds: 10));
      expect(_uploads(smp), isEmpty, reason: 'the upload began on a link the offer was not made on');
      expect(link.firmware, isNull, reason: 'this link measured $name');
    });
  }
}
