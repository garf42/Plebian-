// n.app D13: the device key the server holds is the one the phone signs with. The Keystore
// stands in at biometric_signature's own API (13.3.0: createKeys makes a key under the
// default alias, replacing one there; getKeyInfo reads it without a prompt).
import 'package:biometric_signature/biometric_signature.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/services.dart';

class FakeKeystore extends BiometricSignature {
  String? key;
  bool valid = true;
  int made = 0;

  @override
  Future<KeyCreationResult> createKeys({String? keyAlias, CreateKeysConfig? config, KeyFormat keyFormat = KeyFormat.base64, String? promptMessage}) async {
    made++;
    key = 'key $made';
    valid = true;
    return KeyCreationResult(publicKey: key);
  }

  @override
  Future<KeyInfo> getKeyInfo({String? keyAlias, bool checkValidity = false, KeyFormat keyFormat = KeyFormat.base64}) async =>
      key == null ? KeyInfo(exists: false) : KeyInfo(exists: true, isValid: checkValidity ? valid : null, publicKey: key);
}

void main() {
  test('the device key is made once: a re-pair and any other caller read the same key', () async {
    final ks = FakeKeystore();
    final keys = [await KeystoreSigner(ks).publicKey(), await KeystoreSigner(ks).publicKey()];
    final s = KeystoreSigner(ks);
    keys.add(await s.publicKey());
    keys.add(await s.publicKey());
    expect(keys, ['key 1', 'key 1', 'key 1', 'key 1'], reason: 'a second call replaced the key the server holds');
    expect(ks.made, 1);
  });

  test('a key the system invalidated is made again', () async {
    final ks = FakeKeystore();
    final s = KeystoreSigner(ks);
    expect(await s.publicKey(), 'key 1');
    ks.valid = false; // a fingerprint enrolled since
    expect(await s.publicKey(), 'key 2');
    expect(await s.publicKey(), 'key 2');
  });
}
