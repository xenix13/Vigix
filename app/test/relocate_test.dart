import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:vigix/models.dart';
import 'package:vigix/store.dart';

void main() {
  test('nouvelle adresse : seulement si l\'enregistrée n\'est plus annoncée', () {
    const cur = 'https://192.168.1.10:9100';
    expect(relocationCandidates(cur, []), isNull, reason: 'agent ancien : rien à faire');
    expect(
      relocationCandidates(cur, ['https://192.168.1.10:9100/', 'https://10.8.0.1:9100']),
      isNull,
      reason: 'toujours valable, simplement en déplacement',
    );
    expect(relocationCandidates(cur, ['https://10.0.0.20:9100', 'http://x']), ['https://10.0.0.20:9100']);
  });

  testWidgets('l\'adresse corrigée est enregistrée et part à la synchro', (tester) async {
    FlutterSecureStorage.setMockInitialValues({});
    final store = SiteStore();
    await store.load();
    const s = Site(id: 'a', name: 'Maison', url: 'https://192.168.1.10:9100', token: 't', fingerprint: 'AB');
    await store.add(s);
    final before = store.syncData().updated['a'];
    await tester.pump(const Duration(milliseconds: 5));
    await store.relocate(s, 'https://10.0.0.20:9100');
    expect(store.sites.single.url, 'https://10.0.0.20:9100');
    expect(store.sites.single.fingerprint, 'AB');
    expect(store.syncData().sites['a']!['url'], 'https://10.0.0.20:9100');
    expect(store.syncData().updated['a'], greaterThanOrEqualTo(before!));
  });
}
