// The Omi's installed-bootloader identity (19B10043 on the diagnostics service 19B10040), as
// the pinned firmware serves it and as gatt-map.md asks a client to check it before using the
// digest (Omi_CV1_v3.0.26 omi/firmware/docs/gatt-map.md "Installed bootloader identity";
// boot_identity.c; Omi's app's app/lib/utils/bootloader_fingerprint.dart and its test).
import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/device/omi_device.dart';
import 'package:plebian/device/omi_protocol.dart';

import '../support/mem_transport.dart';

/// The 44 bytes boot_identity.c writes: omi_boot_identity_status_packet (out[0] = 1 schema,
/// out[1] = status, out[2] = 1 SHA-256, out[10] = 1 for the length 0x00010000 LE, the rest 0),
/// then on a measured read the digest at 12 and status 1.
List<int> tagPacket(int status, [List<int>? digest]) {
  final out = List.filled(44, 0);
  out[0] = 1;
  out[1] = status;
  out[2] = 1;
  out[10] = 1;
  if (digest != null) out.setRange(12, 44, digest);
  return out;
}

List<int> bytes(String hex) => [for (var i = 0; i < hex.length; i += 2) int.parse(hex.substring(i, i + 2), radix: 16)];

void main() {
  // n.app_device D13 kill test: a value failing any client check is unknown, never a digest.
  test("the tag's measured packet reads as its digest in lowercase hex", () {
    expect(parseBootloaderSha256(tagPacket(1, bytes(buildBootSha256))), buildBootSha256);
    expect(parseBootloaderSha256(tagPacket(1, List.filled(32, 0xab))), 'ab' * 32);
    expect(bootIdentity(buildBootSha256), tagPacket(1, bytes(buildBootSha256)), reason: "the test support's packet is the tag's");
  });

  test('every status but measured is unknown', () {
    for (final status in [0, 2, 3, 4, 5, 255]) {
      expect(parseBootloaderSha256(tagPacket(status)), isNull, reason: 'status $status');
      expect(parseBootloaderSha256(tagPacket(status, bytes(buildBootSha256))), isNull, reason: 'status $status with a digest');
    }
  });

  test('a value failing any other check is unknown', () {
    final good = tagPacket(1, bytes(buildBootSha256));
    for (var n = 0; n < 44; n++) {
      expect(parseBootloaderSha256(good.sublist(0, n)), isNull, reason: 'length $n');
    }
    expect(parseBootloaderSha256([...good, 0]), isNull, reason: 'length 45');
    for (final (i, why) in [(0, 'schema'), (2, 'algorithm'), (3, 'reserved byte'), (4, 'start'), (5, 'start'), (6, 'start'), (7, 'start'), (8, 'length'), (9, 'length'), (10, 'length'), (11, 'length')]) {
      final bad = List.of(good)..[i] ^= 0x80;
      expect(parseBootloaderSha256(bad), isNull, reason: '$why (byte $i)');
    }
    // 65536 spelled with an out-of-range "byte": [0, 256, 0, 0] sums to it; no byte value does.
    expect(parseBootloaderSha256(List.of(good)..setRange(8, 12, [0, 256, 0, 0])), isNull, reason: 'a non-byte length');
    expect(parseBootloaderSha256(List.of(good)..[12] = 256), isNull, reason: 'a non-byte digest');
    expect(parseBootloaderSha256(List.of(good)..[12] = -1), isNull, reason: 'a negative digest byte');
  });

  test('the link reads the identity; none, a failed read or a bad value is unknown and the link is up', () async {
    for (final (boot, want) in [
      (bootIdentity(buildBootSha256), buildBootSha256),
      (null, null),
      (bootIdentity(buildBootSha256, status: 4), null),
      (bootIdentity(buildBootSha256).sublist(0, 40), null),
    ]) {
      final t = MemTransport(firmware: '3.0.26')..boot = boot;
      final d = OmiDevice(t);
      await d.start();
      expect(d.bootloader, want);
      expect(t.subscribed, contains(audioData), reason: 'the link is set up past it');
      t.boot = boot == null ? bootIdentity('ab' * 32) : null;
      await d.link();
      expect(d.bootloader, boot == null ? 'ab' * 32 : null, reason: 'each link reads it afresh, never borrowing the last');
    }
  });

  // n.app_device D20 kill test.
  testWidgets("an identity the Omi never answers is unknown after Omi's app's 3 s, and the link is set up", (tester) async {
    final t = MemTransport(firmware: '3.0.26')..beforeRead = (c) => c == bootloaderIdentity ? Completer<void>().future : Future.value();
    final d = OmiDevice(t);
    var linked = false;
    unawaited(d.start().then((_) => linked = true));
    await tester.pump(bootloaderReadWait - const Duration(milliseconds: 1));
    expect(linked, isFalse, reason: 'still waiting for the identity');
    await tester.pump(const Duration(milliseconds: 1));
    expect(linked, isTrue, reason: 'the read ended at 3 s');
    expect(d.bootloader, isNull);
    expect(t.subscribed, contains(audioData));
  });

  // n.proof D96 kill test: the test support's loaders are the pin's policy (the tag's
  // omi/firmware/bootloader/cv1-bootloader-policy.json, whose copy tests/firmware checks).
  test("the test support's bootloaders are the pinned policy's", () {
    final policy = jsonDecode(File('../tests/firmware/omi/cv1-bootloader-policy.json').readAsStringSync()) as Map<String, dynamic>;
    expect(approvedBootSha256, policy['approved_boot_sha256'], reason: 'approved_boot_sha256, in its order');
    expect(buildBootSha256, policy['build_boot_sha256']);
  });
}
