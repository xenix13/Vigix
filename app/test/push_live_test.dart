// Bout en bout réel : VIGIX_PUSH_TOPIC=… VIGIX_PUSH_KEY=… flutter test test/push_live_test.dart
// (pendant le test, lancer « vigix test-alert » sur le hub)
import 'dart:async';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:vigix/models.dart';
import 'package:vigix/push/listener.dart';

void main() {
  final topic = Platform.environment['VIGIX_PUSH_TOPIC'];
  final key = Platform.environment['VIGIX_PUSH_KEY'];
  test(
    'alerte du hub reçue et déchiffrée via ntfy.sh',
    () async {
      final site = Site(
        id: 's',
        name: 'Labo',
        url: 'https://x:9100',
        token: 't',
        fingerprint: 'f',
        pushServer: 'https://ntfy.sh',
        pushTopic: topic!,
        pushKey: key!,
      );
      final started = DateTime.now().millisecondsSinceEpoch ~/ 1000;
      final got = Completer<Map<String, dynamic>>();
      final l = PushListener(
        loadSites: () async => [site],
        loadSince: () async => '1s',
        saveSince: (_) async {},
        onMessage: (s, m) {
          if ((m['t'] as int) >= started && !got.isCompleted) got.complete(m);
        },
      );
      await l.start();
      // Le test déclenche l'envoi lui-même, depuis le binaire Go.
      await Future<void>.delayed(const Duration(seconds: 3));
      final r = await Process.run('../bin/vigix', ['test-alert', '--config', '/tmp/vmute/vigix.yaml']);
      expect(r.stdout.toString(), contains('appli Vigix envoyé'));
      final m = await got.future.timeout(const Duration(seconds: 30));
      l.stop();
      expect(m['title'], contains('Vigix fonctionne'));
    },
    skip: topic == null ? 'VIGIX_PUSH_TOPIC non défini' : false,
    timeout: const Timeout(Duration(seconds: 60)),
  );
}
