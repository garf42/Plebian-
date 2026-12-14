// Scenario A27's app half on the emulator: the phone reaches the box over the app's own
// tailnet node, with no Tailscale app and no OS route to the box. tests/seams/tailnet.sh sets
// up the test tailnet (app/tailnet/cmd/testnet, logins required, a GET of the login URL signs
// a node in), the server under test joined to it through its own tsnet, a pairing link with
// the box's tailnet address, and the Omi simulator. The test tries a plain GET from the
// emulator's OS at the box's address, joins through the Pair page's join circle (the login URL opened
// as a browser would), pairs, and runs the skeleton's story: a message and its reply, and the
// Omi's audio landing as a heard row. What it saw is checked by a27OwnNode
// (test/support/seam_scenario.dart): each step a stamped RESULT line under A27, so
// first_red.py records each check's first red; the test fails on any red. Build with
//   --dart-define=TAILNET_CONTROL=<control URL as the emulator reaches it>
//   --dart-define=TAILNET_BOX=<the box's tailnet ip:port> --dart-define=TAILNET_PAIR_CODE=CODE
//   --dart-define=TAILNET_OMI_SIM=http://10.0.2.2:PORT --dart-define=TAILNET_MODEL=URL
//   --dart-define=TAILNET_MODEL_KEY=KEY --dart-define=PLEBIAN_COMMIT=SHA
import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:integration_test/integration_test.dart';
import 'package:plebian/node.dart';
import 'package:plebian/services.dart';
import 'package:plebian/strings.dart';
import 'package:plebian/ui/kit.dart';

import '../test/support/seam_scenario.dart';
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
/// expect() may not be called, so the body records it once the node is joined and
/// a27OwnNode checks it.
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
    final s = A27Seen()..box = box;
    final vault = MemoryVault();
    final p = await PhoneNode.install(vault, view: browse);
    final node = p.node; // null where the APK carries no tailnet library for this ABI

    // A plain GET of the version at the box's tailnet address from the emulator's OS, on a
    // socket of its own: the choke point (HttpOverrides) holds HttpClient alone.
    final b = Uri.parse('http://$box');
    s.osTried = true;
    try {
      final so = await Socket.connect(b.host, b.port, timeout: joinWait);
      so.write('GET /v1/version HTTP/1.0\r\nHost: $box\r\n\r\n');
      final answer = await utf8.decoder.bind(so).join().timeout(joinWait);
      so.destroy();
      final at = answer.indexOf('\r\n\r\n');
      s.osSaid = answer.split('\r\n').first;
      try {
        final j = at < 0 ? null : jsonDecode(answer.substring(at + 4));
        if (j is Map) s.osCommit = j['commit'];
      } on FormatException {
        // not a box's answer
      }
    } on SocketException catch (e) {
      s.osSaid = '$e';
    } on TimeoutException catch (e) {
      s.osSaid = '$e';
    }

    final told = await story(t, emulatorBoot(sim, vault: vault, node: p), addr: box, code: code, sim: sim, modelUrl: modelUrl, modelKey: modelKey,
        onPairPage: () async {
      await t.enterText(fieldText(S.control), control);
      await t.tap(find.bySemanticsLabel('${S.join}: ${S.tailnet.toLowerCase()}'));
      await until(t, () => node?.status().running ?? false, seconds: joinWait.inSeconds);
      // The page draws the word a frame after the node says so.
      await until(t, () => find.byWidgetPredicate((w) => w is Lab && w.text == S.joined).evaluate().isNotEmpty, seconds: joinWait.inSeconds);
      final st = node?.status();
      // The phone's network reaches the node (TailnetNetwork's report, handed in and
      // poked): Android gives the node no interfaces of its own.
      s
        ..browsed = browsed
        ..running = st?.running ?? false
        ..network = st?.network ?? false;
      s.joinedDrawn = find.byWidgetPredicate((w) => w is Lab && w.text == S.joined).evaluate().length == 1;
    });
    final st = node?.status();
    s
      ..target = st?.target
      ..targetDial = st?.targetDial
      ..paired = told.paired
      ..commit = told.commit
      ..replied = told.replied
      ..drawn = told.drawn
      ..heard = told.heard;
    final check = SeamChecks();
    a27OwnNode(s, commit, check);
    check.verify();
  }, skip: skip);
}
