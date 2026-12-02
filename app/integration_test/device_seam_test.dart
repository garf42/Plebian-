// A05/A06, the app's halves, on the emulator: the whole app boots, paired with the server
// under test (a tests/seams/serve.sh of its own on the host, reached as 10.0.2.2), and holds
// the Omi simulator (tests/fixtures/omi) through SimTransport, the one stand-in below the
// device seam, a fresh one of its own. Build with
//   --dart-define=SEAM_SERVER=http://10.0.2.2:PORT --dart-define=SEAM_PAIR_CODE=CODE
//   --dart-define=OMI_SEAM_SIM=http://10.0.2.2:PORT2
import 'package:flutter_test/flutter_test.dart';
import 'package:integration_test/integration_test.dart';
import 'package:plebian/main.dart';
import 'package:plebian/model.dart';
import 'package:plebian/ui/shell.dart';

import '../test/support/fake_server.dart';
import '../test/support/seam_scenario.dart';

const server = String.fromEnvironment('SEAM_SERVER');
const code = String.fromEnvironment('SEAM_PAIR_CODE');
const sim = String.fromEnvironment('OMI_SEAM_SIM');

/// Set by CI: there a missing server or simulator fails this test instead of skipping it.
const required = bool.fromEnvironment('SEAMS');

void main() {
  IntegrationTestWidgetsFlutterBinding.ensureInitialized();

  testWidgets('double-tap ⇒ tap and 100 ms buzz; out of range ⇒ no tap; stored audio lands late; the firmware update', (t) async {
    final boot = await seamBoot(Uri.parse(server), code, Uri.parse(sim));
    AppModel? m;
    await t.pumpWidget(PlebianApp(boot: boot, onOpen: (x) async => m = x));
    for (var i = 0; i < 100 && m == null; i++) {
      await t.pump(const Duration(milliseconds: 100));
    }
    expect(find.byType(Shell), findsOneWidget);
    final omi = OmiControl(Uri.parse(sim));
    final check = SeamChecks();
    await a05DoubleTap(m!, omi, check);
    await a06OutOfRange(m!, omi, check);
    check.verify();
    await firmwareUpdate(m!, omi);
  }, skip: !required && (server.isEmpty || code.isEmpty || sim.isEmpty));
}
