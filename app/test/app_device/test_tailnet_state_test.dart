// Where the app's tailnet node keeps its state and what it asks of the phone (C8, C9;
// D35, D36, D39): the state in the directory Android's backup leaves out, no VpnService,
// no log upload.
import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/node.dart';
import 'package:plebian/services.dart';

import '../support/fake_node.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('the manifest asks for no VPN service', () {
    final manifest = File('android/app/src/main/AndroidManifest.xml').readAsStringSync();
    expect(manifest, isNot(contains('BIND_VPN_SERVICE')));
    expect(manifest, isNot(contains('android.net.VpnService')));
    for (final f in Directory('android/app/src/main/kotlin').listSync(recursive: true).whereType<File>()) {
      expect(f.readAsStringSync(), isNot(contains('VpnService')), reason: f.path);
    }
  });

  test("the node's state lives in no-backup storage", () async {
    final nb = await Directory.systemTemp.createTemp('no_backup');
    addTearDown(() => nb.delete(recursive: true));
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(
        const MethodChannel('org.plebian.app/service'), (call) async => call.method == 'noBackupDir' ? nb.path : null);
    await Directory('${nb.path}/tailnet').create(); // joined before: the node starts at launch
    final node = FakeNode();
    final vault = MemoryVault();
    await vault.write('server', 'http://100.64.0.1:80');
    final p = await PhoneNode.install(vault, node: node, view: (_) async {});
    expect(node.starts.single.dir, '${nb.path}/tailnet');
    expect(node.starts.single.sockets, startsWith(nb.path));
    expect(node.starts.single.target, '100.64.0.1:80');
    expect(p.state, startsWith(nb.path));
    // the directory the channel names is Android's no-backup one
    final kt = File('android/app/src/main/kotlin/org/plebian/app/MainActivity.kt').readAsStringSync();
    expect(kt, contains('"noBackupDir" -> result.success(app.noBackupFilesDir.absolutePath)'));
  });

  test('a node that cannot start leaves the choke point installed and the app running', () async {
    final nb = await Directory.systemTemp.createTemp('no_backup');
    addTearDown(() => nb.delete(recursive: true));
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(
        const MethodChannel('org.plebian.app/service'), (call) async => call.method == 'noBackupDir' ? nb.path : null);
    await Directory('${nb.path}/tailnet').create(); // joined before: the node starts at launch
    final p = await PhoneNode.install(_Unreadable(), node: FakeNode(), view: (_) async {});
    expect(HttpOverrides.current, same(p.overrides));
  });

  test('the node starts with log upload off', () {
    final go = File('tailnet/node.go').readAsStringSync();
    final start = go.indexOf('srv.Start()');
    expect(go.indexOf('envknob.SetNoLogsNoSupport()'), allOf(greaterThan(0), lessThan(start)));
    final sh = File('tailnet/build.sh').readAsStringSync();
    final features = RegExp(r'^features=(.*)$', multiLine: true).firstMatch(sh)!.group(1)!;
    expect(features.split(','), isNot(contains('logtail')));
    expect(sh, contains('featuretags --min'));
  });
}

/// A vault whose reads fail, as the secure storage's may.
class _Unreadable implements Vault {
  @override
  Future<String?> read(String key) => Future.error(PlatformException(code: 'vault'));
  @override
  Future<void> write(String key, String value) async {}
}
