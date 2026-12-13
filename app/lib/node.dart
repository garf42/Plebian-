// The app's own tailnet node as the app holds it (G301): the one choke point every
// client goes through, the node's state in no-backup storage, the node's target
// following the paired box, and the join.
import 'dart:async';
import 'dart:io';

import 'package:flutter/foundation.dart' show visibleForTesting;

import 'device/tailnet.dart';
import 'services.dart';

class PhoneNode {
  PhoneNode._(this.overrides, this.node, this.dir, this.vault, this.view);

  /// A holder that installs nothing: widget tests, whose binding keeps its own
  /// HttpOverrides.
  @visibleForTesting
  PhoneNode.held(Node this.node, this.vault, this.view, {this.dir = '/no-backup'}) : overrides = TailnetOverrides('$dir/tailnet-sockets');

  /// The choke point, HttpOverrides.global.
  final TailnetOverrides overrides;

  /// Null where there is no library (an APK built without it, a host): the choke point
  /// alone, and nothing to join.
  final Node? node;

  /// App-private storage Android leaves out of backup: a restored node key would clone
  /// the phone's tailnet identity on another phone.
  final String dir;
  final Vault vault;

  /// Opens a login URL in the phone's browser.
  final Future<void> Function(String url) view;

  String get state => '$dir/tailnet';

  // The socket's path stays under the unix socket's 108 bytes: noBackupFilesDir is
  // /data/user/<n>/<package>/no_backup, then this and the box's ip:port.
  String get sockets => '$dir/tailnet-sockets';

  /// Installs the choke point for every client the app makes, before any is made
  /// (WebSocket.connect keeps the first HttpClient it makes for the process's life), then
  /// follows the phone's network and starts a node joined before, aimed at the paired box.
  /// main() calls it once; tests hand in [dir], [node] and [view].
  static Future<PhoneNode> install(Vault vault, {String? dir, Node? node, Future<void> Function(String)? view}) async {
    // shortcut: off Android (host tests) there is no no-backup directory and no library;
    // the choke point then works on a temporary one. The app runs on Android only.
    // Without a no-backup directory on Android there is no node: its state would be kept
    // where a backup or a cache clear reaches it.
    final noBackup = dir ?? await LinkService.noBackupDir();
    final nb = noBackup ?? Directory.systemTemp.createTempSync('plebian-node').path;
    final p = PhoneNode._(TailnetOverrides('$nb/tailnet-sockets'), node ?? (Platform.isAndroid && noBackup != null ? Tailnet.tryOpen() : null), nb,
        vault, view ?? LinkService.join);
    HttpOverrides.global = p.overrides;
    if (Platform.isAndroid) followNetwork(p.overrides, p.node);
    // A node that cannot start (the vault unreadable, the library refusing) leaves the
    // choke point installed and the app running; the join starts it again.
    try {
      if (p.node != null && Directory(p.state).existsSync()) await p._start(await vault.read('control') ?? '');
    } catch (_) {}
    return p;
  }

  /// The box's tailnet `ip:port` in a paired base URL; null for any other address
  /// (localhost, the emulator's 10.0.2.2, a LAN address), which the node never carries.
  static String? target(Uri? base) {
    final a = base == null ? null : InternetAddress.tryParse(base.host);
    return a == null || !tailnetAddress(a) ? null : '${a.type == InternetAddressType.IPv6 ? '[${a.address}]' : a.address}:${base!.port}';
  }

  Future<int> _start(String control) async {
    final server = await vault.read('server');
    return node!.start(
        dir: state, hostname: deviceName(), control: control, sockets: sockets, target: target(server == null ? null : Uri.parse(server)) ?? '');
  }

  /// Aims the node at the box [base] names, before pairing as once paired; a box at
  /// another kind of address leaves it as it is.
  void follow(Uri base) {
    final t = target(base);
    if (t != null) node?.setTarget(t);
  }

  Stream<TailnetStatus> changes() => node?.changes() ?? const Stream.empty();

  /// The join circle: the node started with [control] (empty: Tailscale's), and the
  /// login URL it gives opened in the browser. No key is asked of the owner.
  Future<void> join(String control) async {
    final n = node;
    if (n == null) return;
    await vault.write('control', control);
    // A node running with another control server refuses the start: it is stopped (its
    // state stays) and started on the one asked for.
    if (await _start(control) != 0) {
      n.stop();
      await _start(control);
    }
    // shortcut: a control server that never answers leaves this waiting with the circle's
    // press; the next press starts again. Upgrade if a press must end on its own.
    final s = await n.changes().firstWhere((s) => s.running || s.login != null);
    if (!s.running) await view(s.login!);
  }
}
