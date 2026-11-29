// Test de bout en bout contre un vrai agent Go : VIGIX_PAIR=<code de « vigix pair »> flutter test test/live_test.dart
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:vigix/api.dart';
import 'package:vigix/models.dart';

void main() {
  final code = Platform.environment['VIGIX_PAIR'];
  test('appli ↔ agent réel', () async {
    final site = Site.fromPairingCode(code!);
    expect(site, isNotNull, reason: 'code d\'appairage de « vigix pair » illisible');
    final status = await VigixApi(site!).status();
    expect(status.results, isNotEmpty);
    // Mauvaise empreinte : la connexion doit être refusée.
    final fake = Site(
      id: 'x',
      name: 'x',
      url: site.url,
      token: site.token,
      fingerprint: '00:${site.fingerprint.substring(3)}',
    );
    expect(() => VigixApi(fake).status(), throwsA(isA<VigixException>()));
    // Adresse principale injoignable : bascule sur l'adresse de secours.
    final fallback = Site(
      id: 'z',
      name: 'z',
      url: 'https://127.0.0.1:1',
      token: site.token,
      fingerprint: site.fingerprint,
      altUrls: [site.url],
    );
    final viaAlt = await VigixApi(fallback).status();
    expect(viaAlt.results, isNotEmpty);
    expect(VigixApi.activeUrl(fallback), site.url);
    // Couper puis rétablir les alertes d'une mesure depuis l'appli.
    final cpu = status.results.firstWhere((r) => r.target == 'cpu');
    await VigixApi(site).setAlert(cpu, false);
    expect((await VigixApi(site).status()).results.firstWhere((r) => r.key == cpu.key).muted, isTrue);
    await VigixApi(site).setAlert(cpu, true);
    expect((await VigixApi(site).status()).results.firstWhere((r) => r.key == cpu.key).muted, isFalse);
    // Mauvais jeton : refusé aussi.
    final badToken = Site(id: 'y', name: 'y', url: site.url, token: 'x' * 30, fingerprint: site.fingerprint);
    expect(() => VigixApi(badToken).status(), throwsA(isA<VigixException>()));
  }, skip: code == null ? 'VIGIX_PAIR non défini' : false);
}
