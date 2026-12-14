// Scenario A27 on the emulator: the phone reaches the box over the app's own tailnet node,
// with no Tailscale app and no OS route to the box. tests/seams/tailnet.sh sets up the
// test tailnet (app/tailnet/cmd/testnet, logins required, a GET of the login URL signs a
// node in), the server under test joined to it through its own tsnet, a pairing link with
// the box's tailnet address, and the Omi simulator. The test proves the emulator has no
// route to the box, joins through the Pair page's join circle (the login URL opened as a
// browser would), pairs, and runs the skeleton's story: a message and its reply, and the
// Omi's audio landing as a heard row. Build with
//   --dart-define=TAILNET_CONTROL=<control URL as the emulator reaches it>
//   --dart-define=TAILNET_BOX=<the box's tailnet ip:port> --dart-define=TAILNET_PAIR_CODE=CODE
//   --dart-define=TAILNET_OMI_SIM=http://10.0.2.2:PORT --dart-define=TAILNET_MODEL=URL
//   --dart-define=TAILNET_MODEL_KEY=KEY --dart-define=PLEBIAN_COMMIT=SHA
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:integration_test/integration_test.dart';
import 'package:plebian/node.dart';
import 'package:plebian/services.dart';
import 'package:plebian/strings.dart';
import 'package:plebian/ui/kit.dart';

import 'story.dart';

const control = String.fromEnvironment('TAILNET_CONTROL');
const box = String.fromEnvironment('TAILNET_BOX');
const code = String.fromEnvironment('TAILNET_PAIR_CODE');
const sim = String.fromEnvironment('TAILNET_OMI_SIM');
const modelUrl = String.fromEnvironment('TAILNET_MODEL');
const modelKey = String.fromEnvironment('TAILNET_MODEL_KEY');
const commit = String.fromEnvironment('PLEBIAN_COMMIT');

/// Set by CI: there a missing tailnet fails this test instead of skipping it.
const required = bool.fromEnvironment('SEAMS');

/// The acceptance harness's allowance for any reaction (tests/acceptance/tailnet_test.go
/// joinWait).
const joinWait = Duration(seconds: 60);

/// What the login URL answered. The node calls [browse] while the test's body pumps, where
/// expect() may not be called, so the body checks this once the node is joined.
int? browsed;

/// The browser's part of a sign-in: the login URL opened. Its request takes the ordinary
/// route (the control server is not a tailnet address).
Future<void> browse(String url) async {
  final c = HttpClient();
  try {
    final r = await (await c.getUrl(Uri.parse(url))).close();
    await r.drain<void>();
    browsed = r.statusCode;
  } finally {
    c.close();
  }
}

void main() {
  IntegrationTestWidgetsFlutterBinding.ensureInitialized();
  final skip = !required && (control.isEmpty || box.isEmpty || code.isEmpty || sim.isEmpty || modelUrl.isEmpty);

  testWidgets('A27: the box over the app\'s own node, with no OS route; a message, its reply and a heard row', (t) async {
    final vault = MemoryVault();
    final p = await PhoneNode.install(vault, view: browse);
    final node = p.node;
    expect(node, isNotNull, reason: 'the APK carries the tailnet library for this ABI');

    // No OS route: a plain socket to the box's tailnet address does not connect.
    final b = Uri.parse('http://$box');
    await expectLater(Socket.connect(b.host, b.port, timeout: joinWait), throwsA(isA<SocketException>()));

    await story(t, emulatorBoot(sim, vault: vault, node: p),
        addr: box, code: code, sim: sim, modelUrl: modelUrl, modelKey: modelKey, commit: commit, onPairPage: () async {
      expect(find.byWidgetPredicate((w) => w is Lab && w.text == S.notJoined), findsOneWidget);
      await t.enterText(fieldText(S.control), control);
      await t.tap(find.bySemanticsLabel('${S.join}: ${S.tailnet.toLowerCase()}'));
      await until(t, () => node!.status().running, seconds: joinWait.inSeconds);
      final s = node!.status();
      expect(browsed, HttpStatus.ok, reason: 'the login URL opened');
      expect(s.running, isTrue, reason: 'joined: ${s.error}');
      // The phone's network reached the node (TailnetNetwork's report, handed in and
      // poked): Android gives the node no interfaces of its own.
      expect(s.network, isTrue, reason: 'a network change pokes the node');
      expect(find.byWidgetPredicate((w) => w is Lab && w.text == S.joined), findsOneWidget);
    });
    expect(node!.status().target, box, reason: 'the node forwards to the box the pairing link names');
  }, skip: skip);
}
