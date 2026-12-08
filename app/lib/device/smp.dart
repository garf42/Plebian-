// The Omi's firmware update over the Omi link: SMP (mcumgr) and the MCUboot upgrade Omi's
// app runs.
//
// Omi's app (https://github.com/BasedHardware/omi, app/lib/pages/home/firmware_mixin.dart
// startMCUDfu; MIT License, Copyright (c) 2024 Based Hardware Contributors) hands the OTA
// zip's images to Nordic's nRF Connect Device Manager (the mcumgr_flutter plugin 0.4.2,
// BSD-3-Clause, which on Android runs mcumgr-ble 1.8.2, Apache-2.0; Nordic Semiconductor ASA) in
// confirm-only mode, erasing app settings, one request in flight, 4-byte alignment. This is
// that library's path for those settings, as of 1.8.2 (McuMgrBleTransport, ImageUploader and
// Uploader, and the FirmwareUpgradeManager tasks Validate, Upload, EraseStorage, Confirm and
// Reset), with the same SMP header version, requests, sizes, order and waits.
// Changes: it runs over the one link Plebian holds (DeviceTransport) instead of a second GATT
// client of its own; the bootloader-info queries, which select modes CV1's overwrite-only
// MCUboot does not use, are not sent; an image left pending in the secondary slot is uploaded
// over (the firmware sets CONFIG_MCUMGR_GRP_IMG_ALLOW_ERASE_PENDING) instead of reset first.
import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';

import 'transport.dart';

/// The SMP service and characteristic (Zephyr smp_bt.c): write without response, notify.
const smpService = '8d53dc1d-1db7-4cd3-868b-8a527460aa84';
const smpChar = 'da2e7828-fbce-4e01-ae9e-261174997c48';

// --- CBOR (RFC 8949): the subset SMP bodies use ------------------------------------

void _head(BytesBuilder b, int major, int n) {
  if (n < 24) {
    b.addByte(major << 5 | n);
  } else if (n < 0x100) {
    b.add([major << 5 | 24, n]);
  } else if (n < 0x10000) {
    b.add([major << 5 | 25, n >> 8, n & 0xFF]);
  } else {
    b.add([major << 5 | 26, n >> 24 & 0xFF, n >> 16 & 0xFF, n >> 8 & 0xFF, n & 0xFF]);
  }
}

void _put(BytesBuilder b, Object? v) {
  switch (v) {
    case null:
      b.addByte(0xF6);
    case bool x:
      b.addByte(x ? 0xF5 : 0xF4);
    case int x when x >= 0:
      _head(b, 0, x);
    case int x:
      _head(b, 1, -1 - x);
    case Uint8List x:
      _head(b, 2, x.length);
      b.add(x);
    case String x:
      final u = utf8.encode(x);
      _head(b, 3, u.length);
      b.add(u);
    case List x:
      _head(b, 4, x.length);
      for (final e in x) {
        _put(b, e);
      }
    case Map x:
      _head(b, 5, x.length);
      x.forEach((k, e) {
        _put(b, k);
        _put(b, e);
      });
    default:
      throw ArgumentError('no CBOR for ${v.runtimeType}');
  }
}

Uint8List cborEncode(Object? v) {
  final b = BytesBuilder(copy: false);
  _put(b, v);
  return b.takeBytes();
}

/// Decodes one CBOR item; byte strings come back as Uint8List, maps with text keys as
/// `Map<String, Object?>`.
Object? cborDecode(List<int> bytes) => _Reader(bytes).item();

class _Reader {
  _Reader(this.b);
  final List<int> b;
  int i = 0;

  int _n(int info) {
    if (info < 24) return info;
    final len = switch (info) { 24 => 1, 25 => 2, 26 => 4, 27 => 8, _ => throw const FormatException('CBOR length') };
    var n = 0;
    for (var k = 0; k < len; k++) {
      n = n << 8 | b[i++];
    }
    return n;
  }

  Object? item() {
    final ib = b[i++], major = ib >> 5, info = ib & 0x1F;
    if (major == 7) {
      return switch (info) { 20 => false, 21 => true, 22 || 23 => null, _ => throw const FormatException('CBOR simple') };
    }
    if (info == 31) {
      // Indefinite length (zcbor's lists and maps may be): items until the break byte.
      final out = <Object?>[];
      while (b[i] != 0xFF) {
        out.add(item());
      }
      i++;
      return major == 5 ? {for (var k = 0; k < out.length; k += 2) out[k]: out[k + 1]} : out;
    }
    final n = _n(info);
    switch (major) {
      case 0:
        return n;
      case 1:
        return -1 - n;
      case 2:
        return Uint8List.fromList(b.sublist(i, i += n));
      case 3:
        return utf8.decode(b.sublist(i, i += n));
      case 4:
        return [for (var k = 0; k < n; k++) item()];
      case 5:
        final m = <Object?, Object?>{};
        for (var k = 0; k < n; k++) {
          m[item()] = item();
        }
        return m.keys.every((k) => k is String) ? m.cast<String, Object?>() : m;
    }
    throw const FormatException('CBOR major type');
  }
}

/// CBOR sizes as Nordic's library counts them (util/CBOR.java uintLength, stringLength).
int cborUintLength(int n) => n < 24 ? 1 : n < 256 ? 2 : n < 65535 ? 3 : 5;
int cborStringLength(String s) => cborUintLength(s.length) + s.length;

// --- SMP over BLE -------------------------------------------------------------------

/// SMP groups and commands (Zephyr mgmt_defines.h, smp_group_0 and _1 and zephyr_basic).
const opRead = 0, opWrite = 2;

/// The header's protocol version: SMP version 2, as the library sends it (McuManager SMP_VERSION).
const smpVersion = 1;
const groupOs = 0, groupImage = 1, groupBasic = 63;
const idOsReset = 5, idOsParams = 6, idImageState = 0, idImageUpload = 1, idBasicEraseStorage = 0;

/// MGMT_ERR_ENOTSUP: the device has no such command.
const mgmtNotSupported = 8;

class SmpError implements Exception {
  SmpError(this.rc, [this.group]);
  final int rc;
  final int? group; // set for an SMPv2 group error ({"err": {"group", "rc"}})
  @override
  String toString() => 'SmpError(rc $rc${group == null ? '' : ', group $group'})';
}

/// An update's link is gone: the request was not written.
class Unlinked implements Exception {
  const Unlinked();
  @override
  String toString() => 'the link the update began on is gone';
}

/// Nordic's waits (McuManager DEFAULT_TIMEOUT, MEDIUM_TIMEOUT, SHORT_TIMEOUT).
const smpDefaultWait = Duration(seconds: 40), smpMediumWait = Duration(seconds: 5), smpShortWait = Duration(milliseconds: 2500);

/// The SMP client of the link: one per Omi (OmiDevice.smp), so the card's checks and the
/// update share one queue and one sequence: a request at a time on the link, matched to its
/// response by sequence number, each packet split into ATT writes of MTU - 3 and each
/// response merged from its notifications by the header's length (SmpMerger).
class Smp {
  Smp(this.t, this.notifications, {required this.mtu});
  final DeviceTransport t;
  final Stream<List<int>> notifications;

  /// The link's negotiated ATT MTU, read as each request goes out (each link negotiates its own).
  final int Function() mtu;
  int? _buf;

  /// The longest SMP packet the device takes: its reassembly buffer once read (McuMgrParams),
  /// else one write's worth.
  int get maxPacket => _buf ?? mtu() - 3;
  int _seq = 0;
  Future<void> _last = Future.value();

  /// Asked before each write of each request while an update runs (dfu holds it for its
  /// length): false fails the request there with [Unlinked], so nothing of an update is
  /// written once its link is gone, whatever link is up since.
  bool Function()? _live;

  /// Sends one request and returns its response body; a device error throws SmpError.
  Future<Map<String, Object?>> request(int op, int group, int id, Map<String, Object?>? body, Duration wait) {
    final done = _last.then((_) => _request(op, group, id, body, wait));
    _last = done.then((_) {}, onError: (_) {});
    return done;
  }

  Future<Map<String, Object?>> _request(int op, int group, int id, Map<String, Object?>? body, Duration wait) async {
    final seq = _seq = (_seq + 1) & 0xFF;
    final payload = cborEncode(body ?? const <String, Object?>{});
    final packet = [smpVersion << 3 | op, 0, payload.length >> 8, payload.length & 0xFF, group >> 8, group & 0xFF, seq, id, ...payload];
    final got = Completer<Map<String, Object?>>();
    final buf = <int>[];
    final sub = notifications.listen((v) {
      buf.addAll(v);
      while (buf.length >= 8 && buf.length >= 8 + (buf[2] << 8 | buf[3])) {
        final len = 8 + (buf[2] << 8 | buf[3]);
        final rsp = buf.sublist(0, len);
        buf.removeRange(0, len);
        if (rsp[6] != seq || rsp[0] & 7 != op + 1 || got.isCompleted) continue;
        final m = cborDecode(rsp.sublist(8));
        got.complete(m is Map<String, Object?> ? m : const {});
      }
    });
    try {
      final step = mtu() - 3;
      for (var o = 0; o < packet.length; o += step) {
        if (_live?.call() == false) throw const Unlinked();
        await t.write(smpService, smpChar, packet.sublist(o, o + step < packet.length ? o + step : packet.length), withoutResponse: true);
      }
      final m = await got.future.timeout(wait);
      final err = m['err'], rc = m['rc'];
      if (err is Map && err['rc'] is int && err['rc'] != 0) throw SmpError(err['rc'] as int, err['group'] as int?);
      if (rc is int && rc != 0) throw SmpError(rc);
      return m;
    } finally {
      unawaited(sub.cancel()); // nothing waits on the listener's end
    }
  }

  /// McuMgr params: the device's reassembly buffer sets the longest packet.
  Future<void> params() async {
    _buf = null; // no reassembly: packets stay within one write
    try {
      final m = await request(opRead, groupOs, idOsParams, const {}, const Duration(seconds: 1));
      final size = m['buf_size'];
      if (size is int && size > 0) _buf = size;
    } catch (_) {}
  }

  Future<List<ImageSlot>> list() async => ImageSlot.all(await request(opRead, groupImage, idImageState, null, smpMediumWait));
}

/// One slot of the device's image list (img_mgmt_state.c).
class ImageSlot {
  ImageSlot(Map m)
      : image = m['image'] as int? ?? 0,
        slot = m['slot'] as int? ?? 0,
        version = m['version'] as String? ?? '',
        hash = m['hash'] as Uint8List? ?? Uint8List(0),
        pending = m['pending'] == true,
        confirmed = m['confirmed'] == true,
        active = m['active'] == true,
        permanent = m['permanent'] == true;
  final int image, slot;
  final String version;
  final Uint8List hash;
  final bool pending, confirmed, active, permanent;

  static List<ImageSlot> all(Map<String, Object?> m) => [for (final s in (m['images'] as List? ?? const [])) if (s is Map) ImageSlot(s)];
}

bool sameBytes(List<int> a, List<int> b) {
  if (a.length != b.length) return false;
  for (var i = 0; i < a.length; i++) {
    if (a[i] != b[i]) return false;
  }
  return true;
}

/// One MCUboot image of the package: its image number, its SHA-256 TLV (what the device lists
/// for a slot holding it) and its bytes.
class FirmwareImage {
  FirmwareImage(this.index, this.hash, this.data);
  final int index;
  final Uint8List hash, data;

  /// Whether [data] is the image [hash] names: MCUboot's digest of an image is the SHA-256 of
  /// its header, body and protected TLVs (bootutil image.h image_header: ih_hdr_size at 8,
  /// ih_protect_tlv_size at 10, ih_img_size at 12, little-endian; bootutil_img_hash).
  bool get whole {
    if (data.length < 16) return false;
    final h = ByteData.sublistView(data);
    final end = h.getUint16(8, Endian.little) + h.getUint32(12, Endian.little) + h.getUint16(10, Endian.little);
    return end <= data.length && sameBytes(sha256.convert(Uint8List.sublistView(data, 0, end)).bytes, hash);
  }
}

/// The stages the update passes through, as the library reports them (FirmwareUpgradeManager.State).
enum DfuStage { validate, upload, eraseStorage, confirm, reset }

/// The library's chunk failures before an upload gives up (Uploader MAX_CHUNK_FAILURES).
const maxChunkFailures = 5;

/// The memory alignment Omi's app leaves at the library's default (ImageUploadAlignment.fourByte).
const uploadAlignment = 4;

/// Runs the update in confirm-only mode with app settings erased, as Omi's app configures it
/// (FirmwareUpgradeConfiguration: estimatedSwapTime 0, eraseAppSettings true, pipelineDepth 1,
/// fourByte alignment, confirmOnly). Returns once the device has taken the reset; returns at
/// once when the device already runs every image confirmed. [progress] is the upload's
/// fraction sent. Every write of every request it makes first asks [live], in one place
/// (Smp._request): once it answers false the update fails with [Unlinked] and writes nothing
/// more. The update is bound to its link as Omi's app binds the bootloader it read to its
/// connection (Omi_CV1_v3.0.26 app/lib/services/devices/firmware_device_session.dart
/// isCurrent: the same connection, connected, the same connectionEpoch). What a link's end can
/// still let through is the one write already handed to the transport.
Future<void> dfu(Smp smp, List<FirmwareImage> images, {required bool Function() live, void Function(DfuStage)? stage, void Function(double)? progress}) async {
  if (smp._live != null) throw StateError('an update holds this link');
  smp._live = live;
  try {
    await _dfu(smp, images, stage, progress);
  } finally {
    smp._live = null;
  }
}

Future<void> _dfu(Smp smp, List<FirmwareImage> images, void Function(DfuStage)? stage, void Function(double)? progress) async {
  stage?.call(DfuStage.validate);
  await smp.params();
  final slots = await smp.list();
  final upload = <FirmwareImage>[], confirm = <FirmwareImage>[];
  var reset = false;
  for (final im in images) {
    ImageSlot? found;
    for (final s in slots) {
      if (s.image == im.index && sameBytes(s.hash, im.hash)) found = s;
    }
    if (found == null) upload.add(im);
    var permanent = found?.permanent ?? false;
    if (!permanent && !(found?.confirmed ?? false)) {
      confirm.add(im);
      permanent = true;
    }
    if (permanent) reset = true;
  }
  if (!reset) return; // every image already runs, confirmed (Validate)
  for (final im in upload) {
    stage?.call(DfuStage.upload);
    await _upload(smp, im, progress);
  }
  stage?.call(DfuStage.eraseStorage);
  try {
    await smp.request(opWrite, groupBasic, idBasicEraseStorage, null, smpDefaultWait);
  } on SmpError catch (e) {
    // Erase storage came with NCS 1.8; a device without it updates all the same (EraseStorage).
    if (e.rc != mgmtNotSupported && e.group == null) rethrow;
  }
  for (final im in confirm) {
    stage?.call(DfuStage.confirm);
    final listed = ImageSlot.all(await smp.request(opWrite, groupImage, idImageState, {'hash': im.hash, 'confirm': true}, smpShortWait));
    final s = listed.where((s) => sameBytes(s.hash, im.hash));
    if (s.isEmpty) throw StateError('the confirmed image is not listed');
    // Not permanent: MCUboot's downgrade prevention refused the version (Confirm task).
    if (!s.first.permanent && !s.first.confirmed) throw StateError('downgrade forbidden');
  }
  stage?.call(DfuStage.reset);
  try {
    await smp.request(opWrite, groupOs, idOsReset, null, smpShortWait);
  } on TimeoutException {
    // The device may restart before its answer goes out; the image it comes back on tells.
  }
}

/// The longest chunk of [size] bytes an upload request at [offset] can carry (Uploader
/// getMaxChunkSize for the BLE scheme, its map counted as 2 bytes, with ImageUploader's
/// first-packet "sha" and "image").
int chunkSize(int maxPacket, int offset, int size, int image) {
  var combined = 8 + 2 + cborStringLength('data') + cborStringLength('off') + cborUintLength(offset);
  if (offset == 0) {
    combined += cborStringLength('len') + cborUintLength(size);
    combined += cborStringLength('sha') + cborUintLength(32) + 32;
    if (image > 0) combined += cborStringLength('image') + cborUintLength(image);
  }
  final maxData = maxPacket - combined;
  final chunk = maxPacket - combined - cborUintLength(maxData);
  final n = chunk < size - offset ? chunk : size - offset;
  return offset + n < size ? n ~/ uploadAlignment * uploadAlignment : n;
}

Future<void> _upload(Smp smp, FirmwareImage im, void Function(double)? progress) async {
  final data = im.data, size = data.length;
  final failures = <int, int>{};
  var off = 0;
  progress?.call(0);
  while (off < size) {
    final n = chunkSize(smp.maxPacket, off, size, im.index);
    final req = <String, Object?>{'data': Uint8List.sublistView(data, off, off + n), 'off': off};
    if (off == 0) {
      req['len'] = size;
      if (im.index > 0) req['image'] = im.index;
      req['sha'] = Uint8List.fromList(sha256.convert(data).bytes);
    }
    // The first chunk waits while the device erases the slot (Uploader).
    final wait = off == 0 ? smpDefaultWait : smpShortWait;
    Map<String, Object?> rsp;
    try {
      rsp = await smp.request(opWrite, groupImage, idImageUpload, req, wait);
    } on SmpError {
      rethrow;
    } on Unlinked {
      rethrow;
    } catch (e) {
      if ((failures[off] = (failures[off] ?? 0) + 1) >= maxChunkFailures) rethrow;
      continue; // resend this chunk
    }
    if (rsp['match'] == false) throw StateError('the device holds bytes other than those sent');
    final next = rsp['off'] as int? ?? off;
    if (next < off + n && (failures[off] = (failures[off] ?? 0) + 1) >= maxChunkFailures) {
      throw StateError('chunk at $off not taken');
    }
    off = next;
    progress?.call(off / size);
  }
}
