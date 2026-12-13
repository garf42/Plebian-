// The app's tailnet node as widget tests see it: the library's status, set by the test,
// and every call the app makes to it.
import 'dart:async';

import 'package:plebian/device/tailnet.dart';

class FakeNode implements Node {
  FakeNode({this.state = 'NoState', this.login, this.keyExpiry, this.startsWith});

  String state;
  String? login;
  DateTime? keyExpiry;

  /// What a start does to the node (default: Starting, with a login URL to open).
  void Function(FakeNode)? startsWith;
  final starts = <({String dir, String hostname, String control, String sockets, String target})>[];
  final targets = <String>[];
  int stops = 0;
  String target = '';
  final _c = StreamController<TailnetStatus>.broadcast();

  void push() => _c.add(status());

  @override
  int start({required String dir, required String hostname, String control = '', required String sockets, String target = ''}) {
    starts.add((dir: dir, hostname: hostname, control: control, sockets: sockets, target: target));
    this.target = target;
    (startsWith ?? (n) => n
      ..state = 'Starting'
      ..login = 'https://login.tailnet.test/a/1')(this);
    push();
    return 0;
  }

  @override
  int setTarget(String target) {
    targets.add(target);
    this.target = target;
    push();
    return 0;
  }

  @override
  int setInterfaces(String network) => 0;
  @override
  int poke() => 0;
  @override
  int stop() {
    stops++;
    state = 'Stopped';
    push();
    return 0;
  }

  @override
  TailnetStatus status() => TailnetStatus({'state': state, 'login': login, 'key_expiry': keyExpiry?.toUtc().toIso8601String(), 'target': target});

  @override
  Stream<TailnetStatus> changes() async* {
    yield status();
    yield* _c.stream;
  }
}
