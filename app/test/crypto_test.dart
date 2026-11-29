import 'package:flutter_test/flutter_test.dart';
import 'package:vigix/push/crypto.dart';

void main() {
  test('sealMessage / openSealed : aller-retour, sans remplissage base64', () async {
    const key = 'AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8';
    final s = await sealMessage(key, {'type': 'offer', 'sid': 'x'});
    expect(s.contains('='), isFalse);
    expect((await openSealed(key, s))!['sid'], 'x');
    expect(await openSealed('BAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8', s), isNull);
  });
}
