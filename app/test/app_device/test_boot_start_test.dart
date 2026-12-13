// The foreground service holding the Omi link and the tailnet node starts at boot, with
// nothing opened (C10, D38, G313), read from the manifest and the receiver's source.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

void main() {
  test('the boot receiver starts the connected-device service', () {
    final m = File('android/app/src/main/AndroidManifest.xml').readAsStringSync();
    expect(m, contains('android.permission.RECEIVE_BOOT_COMPLETED'));
    final receiver = RegExp(r'<receiver\s[^>]*android:name="\.BootReceiver"[\s\S]*?</receiver>').firstMatch(m)?.group(0);
    expect(receiver, isNotNull);
    expect(receiver, contains('android.intent.action.BOOT_COMPLETED'));
    final service = RegExp(r'<service\s[^>]*android:name="\.LinkService"[^>]*>').firstMatch(m)?.group(0);
    expect(service, contains('android:foregroundServiceType="connectedDevice"'));

    final kt = File('android/app/src/main/kotlin/org/plebian/app/BootReceiver.kt').readAsStringSync();
    expect(kt, contains('Intent.ACTION_BOOT_COMPLETED'));
    expect(kt, contains('startForegroundService(Intent(context, LinkService::class.java))'));
    final svc = File('android/app/src/main/kotlin/org/plebian/app/LinkService.kt').readAsStringSync();
    expect(svc, contains('Engine.ensure(this)'), reason: 'the service starts the engine that runs the node and the Omi link');
    expect(svc, contains('FOREGROUND_SERVICE_TYPE_CONNECTED_DEVICE'));
  });
}
