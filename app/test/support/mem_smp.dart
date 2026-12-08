// An Omi's SMP server and MCUboot in memory, for tests that run without the Omi simulator:
// the same behaviour tests/fixtures/omi/smp.go serves (reassembly by header length,
// responses in notifications of MTU - 3, image 0's two slots, upload, confirm, storage erase,
// and a reset that drops the link and comes back on the confirmed image).
import 'dart:async';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';
import 'package:plebian/device/smp.dart';

import 'mem_transport.dart';

/// An MCUboot image as imgtool lays one out: header, [body], the [protected] TLV area when there
/// is one, then the TLV area with the SHA-256 of all three. Returns the image and that hash.
(Uint8List, Uint8List) signedImage(String version, List<int> body, {List<int> protected = const []}) {
  final v = [...version.split('.').map(int.parse), 0, 0, 0];
  final h = ByteData(32)
    ..setUint32(0, 0x96f3b83d, Endian.little)
    ..setUint16(8, 32, Endian.little)
    ..setUint16(10, protected.length, Endian.little)
    ..setUint32(12, body.length, Endian.little)
    ..setUint8(20, v[0])
    ..setUint8(21, v[1])
    ..setUint16(22, v[2], Endian.little);
  final img = [...h.buffer.asUint8List(), ...body, ...protected];
  final sum = sha256.convert(img).bytes;
  final tlv = ByteData(8)
    ..setUint16(0, 0x6907, Endian.little)
    ..setUint16(2, 4 + 4 + 32, Endian.little)
    ..setUint16(4, 0x10, Endian.little)
    ..setUint16(6, 32, Endian.little);
  return (Uint8List.fromList([...img, ...tlv.buffer.asUint8List(), ...sum]), Uint8List.fromList(sum));
}

/// The SHA-256 TLV and version of an image the device holds; null when the bytes are none.
(Uint8List, String)? readImage(List<int> b) {
  if (b.length < 32) return null;
  final d = ByteData.sublistView(Uint8List.fromList(b));
  if (d.getUint32(0, Endian.little) != 0x96f3b83d) return null;
  final end = d.getUint16(8, Endian.little) + d.getUint32(12, Endian.little) + d.getUint16(10, Endian.little);
  if (end + 8 + 32 > b.length || d.getUint16(end, Endian.little) != 0x6907 || d.getUint16(end + 4, Endian.little) != 0x10) return null;
  return (Uint8List.fromList(b.sublist(end + 8, end + 40)), '${b[20]}.${b[21]}.${d.getUint16(22, Endian.little)}');
}

class MemSmp {
  MemSmp(this.t, {required this.running, required this.runningVersion}) {
    t.onSmp = _write;
  }
  final MemTransport t;
  Uint8List running; // the primary slot's hash
  String runningVersion;
  Uint8List? secondary;
  String secondaryVersion = '';
  bool pending = false, permanent = false;
  final _up = BytesBuilder();
  int _size = 0;
  final _buf = <int>[];

  /// What the phone asked, in order: "params", "list", "upload OFF", "erase", "confirm", "reset".
  final asked = <String>[];

  /// Any ATT write longer than MTU - 3 the phone sent (none may be), and the longest packet.
  int oversized = 0, longest = 0;
  int get mtu => t.deviceMtu;

  /// Set: the device takes a confirm but MCUboot boots the old image (downgrade prevention).
  bool refuseBoot = false;

  /// Writes that reached the device while it still owed an answer: more than one request
  /// in flight on the link (the library keeps one).
  int overlapped = 0;
  int _owed = 0;

  void _write(List<int> v) {
    if (v.length > mtu - 3) oversized++;
    if (_owed > 0) overlapped++;
    _buf.addAll(v);
    if (_buf.length < 8 || _buf.length < 8 + (_buf[2] << 8 | _buf[3])) return;
    final len = 8 + (_buf[2] << 8 | _buf[3]);
    final pkt = _buf.sublist(0, len);
    if (len > longest) longest = len;
    _buf.removeRange(0, len);
    final req = (cborDecode(pkt.sublist(8)) as Map?)?.cast<String, Object?>() ?? {};
    final (rsp, after) = _handle(pkt[0] & 7, pkt[4] << 8 | pkt[5], pkt[7], req);
    final body = cborEncode(rsp);
    final whole = [pkt[0] + 1, 0, body.length >> 8, body.length & 0xFF, pkt[4], pkt[5], pkt[6], pkt[7], ...body];
    _owed++;
    scheduleMicrotask(() {
      _owed--;
      for (var o = 0; o < whole.length; o += mtu - 3) {
        t.notify(smpChar, whole.sublist(o, o + mtu - 3 < whole.length ? o + mtu - 3 : whole.length));
      }
      after?.call();
    });
  }

  Map<String, Object?> _list() => {
        'images': [
          {'image': 0, 'slot': 0, 'version': runningVersion, 'hash': running, 'bootable': true, 'pending': false, 'confirmed': true, 'active': true, 'permanent': false},
          if (secondary != null)
            {'image': 0, 'slot': 1, 'version': secondaryVersion, 'hash': secondary, 'bootable': true, 'pending': pending, 'confirmed': false, 'active': false, 'permanent': permanent},
        ],
        'splitStatus': 0,
      };

  (Map<String, Object?>, void Function()?) _handle(int op, int group, int id, Map<String, Object?> req) {
    switch ((group, id, op)) {
      case (0, 6, 0):
        asked.add('params');
        return ({'buf_size': 2475, 'buf_count': 4}, null);
      case (1, 0, 0):
        asked.add('list');
        return (_list(), null);
      case (1, 1, 2):
        final off = req['off'] as int, data = req['data'] as Uint8List;
        asked.add('upload $off');
        if (off == 0) {
          _up.clear();
          _size = req['len'] as int;
          secondary = null;
          pending = permanent = false;
        }
        if (off != _up.length) return ({'off': _up.length}, null);
        _up.add(data);
        if (_up.length >= _size) {
          final r = readImage(_up.toBytes());
          secondary = r?.$1;
          secondaryVersion = r?.$2 ?? '';
        }
        return ({'off': _up.length}, null);
      case (1, 0, 2):
        asked.add('confirm');
        if (secondary == null || !sameBytes(req['hash'] as List<int>, secondary!)) return ({'rc': 5}, null);
        pending = true;
        permanent = req['confirm'] == true;
        return (_list(), null);
      case (63, 0, 2):
        asked.add('erase');
        return ({}, null);
      case (0, 5, 2):
        asked.add('reset');
        return ({}, _reboot);
    }
    return ({'rc': 8}, null);
  }

  void _reboot() {
    t.setConnected(false);
    if (secondary != null && pending && !refuseBoot) {
      running = secondary!;
      runningVersion = secondaryVersion;
      t.firmware = secondaryVersion;
    }
    secondary = null;
    pending = permanent = false;
    t.setConnected(true);
  }

  static String hex(List<int> b) => b.map((e) => e.toRadixString(16).padLeft(2, '0')).join();

  /// GET /v1/firmware for a package holding [image] with [hash], built from [version], whose tag
  /// approves [bootloaders].
  static Map<String, Object?> meta(String version, Uint8List hash, int size, {List<String> bootloaders = approvedBootSha256}) => {
        'tag': 'Omi_CV1_v$version',
        'model': 'Omi CV 1',
        'firmware': version,
        'bootloaders': bootloaders,
        'images': [
          {'image': 0, 'version': version, 'hash': hex(hash), 'size': size},
        ],
      };
}
