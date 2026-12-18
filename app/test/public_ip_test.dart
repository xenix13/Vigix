import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:vigix/models.dart';
import 'package:vigix/store.dart';

void main() {
  test('adresse publique : affichée, et l\'adresse de secours suit un changement d\'opérateur', () async {
    FlutterSecureStorage.setMockInitialValues({});
    final store = SiteStore();
    await store.load();
    const site = Site(id: 'a', name: 'Bureau', url: 'https://192.168.1.10:9100', token: 't', fingerprint: 'f');
    await store.add(site);
    Site cur() => store.sites.firstWhere((s) => s.id == 'a');
    expect(cur().shownAddress, '192.168.1.10:9100', reason: 'inconnue : adresse locale');

    await store.learnPublicIp(cur(), '203.0.113.7');
    expect(cur().shownAddress, '203.0.113.7');
    expect(cur().altUrls, isEmpty, reason: 'pas de secours sans le demander');

    await store.setFollowPublic(cur(), true);
    expect(cur().altUrls, ['https://203.0.113.7:9100']);

    await store.learnPublicIp(cur(), '198.51.100.9'); // nouvel opérateur
    expect(cur().altUrls, ['https://198.51.100.9:9100']);

    await store.setFollowPublic(cur(), false);
    expect(cur().altUrls, isEmpty);
    expect(Site.fromJson(cur().toJson()).publicIp, '198.51.100.9', reason: 'gardée sur le téléphone');
  });
}
