// The prefab probe for biometric_signature 13.3.0, on the emulator with a fingerprint
// enrolled (tests/seams/enroll_finger.py, the sensor touched through the emulator console):
// the app's KeystoreSigner makes the device key in the Android Keystore (createKeys) and a second
// signer reads that key back (getKeyInfo) instead of making another; the
// server under test pairs it, and the door's open (POST /v1/admin/door {"door":"open"}) signed
// behind BiometricPrompt verifies there against that public key (ecdsa.VerifyASN1 over the
// body's SHA-256): 200, with the door's URL and a token of 32 random bytes; the same
// signature over a changed body: 403; the close, signed the same way, leaves the server's
// door as it was found. Build with
//   --dart-define=SEAM_SERVER=http://10.0.2.2:PORT --dart-define=KEY_PAIR_CODE=CODE
import 'dart:convert';
import 'dart:typed_data';

import 'package:biometric_signature/biometric_signature.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:integration_test/integration_test.dart';
import 'package:plebian/api.dart';
import 'package:plebian/services.dart';

const server = String.fromEnvironment('SEAM_SERVER');
const code = String.fromEnvironment('KEY_PAIR_CODE');

/// Set by CI: there a missing server or code fails this probe instead of skipping it.
const required = bool.fromEnvironment('SEAMS');

void main() {
  IntegrationTestWidgetsFlutterBinding.ensureInitialized();

  testWidgets("createKeys, the door's open signed behind the fingerprint, verified by the server with the public key", (t) async {
    final available = await BiometricSignature().biometricAuthAvailable();
    expect(available.canAuthenticate, isTrue, reason: 'a strong biometric enrolled: ${available.reason}');
    final signer = KeystoreSigner(), vault = MemoryVault();
    final key = await signer.publicKey();
    expect(base64.decode(key).length, 91, reason: 'base64 SPKI DER of a P-256 key (91 bytes)');
    expect(await KeystoreSigner().publicKey(), key, reason: 'a second call reads the key the first made (getKeyInfo) and makes none');
    await pair(vault, signer, Uri.parse(server), code);
    final api = HttpApi(Uri.parse(server), await vault.read('token'));
    final open = await signed(api, signer, '/v1/admin/door', {'door': 'open'}); // throws ApiError unless 200
    expect(open, isA<Map>());
    expect((open as Map).keys.toSet(), {'url', 'token'}, reason: 'the open answers the URL and the token, nothing else');
    expect(Uri.tryParse('${open['url']}')?.path, '/mcp', reason: 'the door serves /mcp: ${open['url']}');
    expect(RegExp(r'^[A-Za-z0-9_-]{43}$').hasMatch('${open['token']}'), isTrue, reason: 'URL-safe base64 of 32 bytes, no padding');

    final body = Uint8List.fromList(utf8.encode(jsonEncode({'door': 'open', 'nonce': 'probe-changed', 'at': DateTime.now().toUtc().toIso8601String()})));
    final sig = await signer.sign(body);
    body[body.length - 3] ^= 1; // one bit of the body (the time's last letter), after signing
    await expectLater(api.send('POST', '/v1/admin/door', raw: body, headers: {'X-Plebian-Signature': sig, 'Content-Type': 'application/json'}),
        throwsA(isA<ApiError>().having((e) => e.status, 'status', 403)));
    expect(await signed(api, signer, '/v1/admin/door', {'door': 'close'}), anyOf(isNull, isEmpty), reason: 'close answers {}');
  }, skip: !required && (server.isEmpty || code.isEmpty));
}
