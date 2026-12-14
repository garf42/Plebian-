// The tailnet library as the APK carries it (D41): one per ABI the APK ships, and on the
// 64-bit ABIs every LOAD segment aligned to 16 KB (developer.android.com/guide/practices/
// page-sizes), read from the ELF program headers of the libraries app/tailnet/build.sh
// lays in jniLibs. Skipped where they are not built (no NDK); CI builds them first.
//
// PLEBIAN_TAILNET_LIBS points the test at another directory laid out by ABI.
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';

/// The page size Android 15+ devices may run with, in bytes (the page-size guide).
const page16k = 16384;

/// The ABIs the APK ships (build.sh android) and whether each is 64-bit.
const abis = {'arm64-v8a': true, 'armeabi-v7a': false, 'x86_64': true};

final dir = Platform.environment['PLEBIAN_TAILNET_LIBS'] ?? 'android/app/src/main/jniLibs';

/// The p_align of every PT_LOAD segment of the ELF file [b] (32- or 64-bit, little endian).
List<int> loadAligns(Uint8List b) {
  final d = ByteData.sublistView(b);
  expect(b.sublist(0, 4), [0x7f, 0x45, 0x4c, 0x46], reason: 'not ELF');
  final is64 = b[4] == 2;
  const le = Endian.little;
  final phoff = is64 ? d.getUint64(0x20, le) : d.getUint32(0x1c, le);
  final phentsize = d.getUint16(is64 ? 0x36 : 0x2a, le);
  final phnum = d.getUint16(is64 ? 0x38 : 0x2c, le);
  return [
    for (var i = 0; i < phnum; i++)
      if (d.getUint32(phoff + i * phentsize, le) == 1) // PT_LOAD
        is64 ? d.getUint64(phoff + i * phentsize + 0x30, le) : d.getUint32(phoff + i * phentsize + 0x1c, le),
  ];
}

void main() {
  // The directory is in the tree (its .gitignore); any library in it means a build.
  final built = abis.keys.any((abi) => File('$dir/$abi/libplebian_tailnet.so').existsSync());
  test("each ABI's library has its LOAD segments 16 KB aligned", () {
    for (final MapEntry(key: abi, value: is64) in abis.entries) {
      final f = File('$dir/$abi/libplebian_tailnet.so');
      expect(f.existsSync(), isTrue, reason: '${f.path}: the APK ships $abi');
      final aligns = loadAligns(f.readAsBytesSync());
      expect(aligns, isNotEmpty, reason: f.path);
      if (is64) expect(aligns.where((a) => a % page16k != 0), isEmpty, reason: '${f.path}: LOAD alignments $aligns');
    }
  }, skip: built ? null : 'no library in $dir (app/tailnet/build.sh android)');
}
