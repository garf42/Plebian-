// The platform halves the other integration tests stand in for through Boot, on the emulator
// (the prefab row "material_ui … crypto"): flutter_secure_storage behind the app's SecureVault,
// and path_provider's application support directory, Boot's dir on a phone.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:integration_test/integration_test.dart';
import 'package:path_provider/path_provider.dart';
import 'package:plebian/services.dart';

void main() {
  IntegrationTestWidgetsFlutterBinding.ensureInitialized();

  testWidgets('the secure vault keeps what it is given; the support directory takes a file', (t) async {
    final vault = SecureVault(), key = 'probe-${DateTime.now().microsecondsSinceEpoch}';
    expect(await vault.read(key), isNull);
    await vault.write(key, 'plebian://pair?addr=10.0.2.2:80&code=probe');
    expect(await vault.read(key), 'plebian://pair?addr=10.0.2.2:80&code=probe');

    final dir = await getApplicationSupportDirectory();
    final f = File('${dir.path}/probe-$key')..writeAsStringSync(key);
    expect(f.readAsStringSync(), key);
    f.deleteSync();
  });
}
