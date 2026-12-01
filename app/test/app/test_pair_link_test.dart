// n.app D10, PL-07: a pairing link names the box's tailnet address at port 80 (the tailnet's
// HTTP port). Dart's Uri drops a scheme's default port, so a check for an explicit port would
// refuse every tailnet link; the emulator tests use random ports and never see it.
import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/services.dart';

void main() {
  test('a tailnet pairing link at port 80 is taken', () {
    final p = parsePair('plebian://pair?addr=100.64.0.1:80&code=K7QX');
    expect(p, isNotNull, reason: 'the tailnet link was refused');
    expect(p!.$1.host, '100.64.0.1');
    expect(p.$1.port, 80);
    expect(p.$2, 'K7QX');
  });

  test('a link on another port is taken with that port', () {
    final p = parsePair('plebian://pair?addr=127.0.0.1:40401&code=A');
    expect(p?.$1.port, 40401);
  });

  test('a link without a port, a path, a code or the pair host is refused', () {
    for (final s in [
      'plebian://pair?addr=100.64.0.1&code=A',
      'plebian://pair?addr=100.64.0.1:80/x&code=A',
      'plebian://pair?addr=100.64.0.1:80',
      'plebian://other?addr=100.64.0.1:80&code=A',
      'http://pair?addr=100.64.0.1:80&code=A',
    ]) {
      expect(parsePair(s), isNull, reason: s);
    }
  });
}
