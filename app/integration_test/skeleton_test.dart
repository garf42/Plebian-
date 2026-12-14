// The walking skeleton on the emulator, against the server under test (built from
// the same commit, started by tests/seams/serve.sh on the host) and the Omi
// simulator: pair, the model connected, connect the Omi, send a message, see the
// agent's reply on Today, and see a heard row land (story.dart). Build with
//   --dart-define=SERVER=http://10.0.2.2:PORT --dart-define=PAIR_CODE=CODE
//   --dart-define=OMI_SIM=http://10.0.2.2:PORT2
//   --dart-define=MODEL=<the model fixture's /anthropic URL, as the server reaches it>
//   --dart-define=MODEL_KEY=KEY --dart-define=PLEBIAN_COMMIT=SHA
import 'package:flutter_test/flutter_test.dart';
import 'package:integration_test/integration_test.dart';

import 'story.dart';

const server = String.fromEnvironment('SERVER');
const code = String.fromEnvironment('PAIR_CODE');
const sim = String.fromEnvironment('OMI_SIM');
const modelUrl = String.fromEnvironment('MODEL');
const modelKey = String.fromEnvironment('MODEL_KEY');
const commit = String.fromEnvironment('PLEBIAN_COMMIT');

/// Set by CI: there a missing server fails this test instead of skipping it.
const required = bool.fromEnvironment('SEAMS');

void main() {
  IntegrationTestWidgetsFlutterBinding.ensureInitialized();

  testWidgets('pair, Omi, a message and its reply, a heard row', (t) async {
    final told = await story(t, emulatorBoot(sim), addr: Uri.parse(server).authority, code: code, sim: sim, modelUrl: modelUrl, modelKey: modelKey);
    expect(told.paired, isTrue, reason: 'paired: the Shell shows');
    expect(told.commit, commit, reason: 'the server is the one built from the commit under test');
    expect(told.replied, isTrue, reason: 'the agent replied in chat');
    expect(told.drawn, isTrue, reason: "Plebian's message drawn in chat");
    expect(told.heard, greaterThan(0), reason: 'a heard row landed');
  }, skip: !required && (server.isEmpty || code.isEmpty || sim.isEmpty || modelUrl.isEmpty));
}
