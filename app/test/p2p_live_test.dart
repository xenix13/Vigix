// ignore_for_file: avoid_print
// Accès distant réel : agent joignable seulement par le canal pair-à-pair.
// VIGIX_P2P_SITE="sujet|clé|jeton|empreinte" flutter test test/p2p_live_test.dart
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:vigix/api.dart';
import 'package:vigix/models.dart';

void main() {
  final env = Platform.environment['VIGIX_P2P_SITE'];
  test(
    'hors du réseau local : passage par le pair-à-pair',
    () async {
      final [topic, key, token, fp] = env!.split('|');
      final site = Site(
        id: 'p2p',
        name: 'distant',
        url: 'https://192.0.2.1:9100', // injoignable, comme depuis l'extérieur
        token: token,
        fingerprint: fp,
        pushServer: 'https://ntfy.sh',
        pushTopic: topic,
        pushKey: key,
      );
      final sw = Stopwatch()..start();
      final s = await VigixApi(site).status();
      print('statut reçu en ${sw.elapsedMilliseconds} ms par ${VigixApi.activeUrl(site)}');
      expect(s.results, isNotEmpty);
      expect(VigixApi.activeUrl(site), VigixApi.p2p);
    },
    skip: env == null ? 'VIGIX_P2P_SITE non défini' : null,
    timeout: const Timeout(Duration(minutes: 2)),
  );
}
