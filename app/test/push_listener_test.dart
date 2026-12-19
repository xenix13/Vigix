import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:vigix/models.dart';
import 'package:vigix/push/listener.dart';
import 'package:vigix/push/service.dart';

void main() {
  test('relances répétées : une seule boucle d\'écoute, chaque alerte une seule fois', () async {
    // Faux serveur ntfy : chaque connexion reçoit le même message (comme après une reconnexion).
    final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    var connections = 0;
    server.listen((req) async {
      connections++;
      req.response
        ..bufferOutput = false
        ..headers.contentType = ContentType('application', 'x-ndjson');
      req.response.writeln(jsonEncode({'event': 'open'}));
      req.response.writeln(jsonEncode({'event': 'message', 'id': 'm1', 'topic': 'tp', 'message': 'scelle'}));
      await req.response.flush();
      await Future<void>.delayed(const Duration(seconds: 30)); // flux ouvert
      await req.response.close();
    });
    final site = Site(
      id: 's',
      name: 'Home',
      url: 'https://192.168.1.10:9100',
      token: 't',
      fingerprint: 'f',
      pushServer: 'http://127.0.0.1:${server.port}',
      pushTopic: 'tp',
      pushKey: 'k',
    );
    final got = <String>[];
    final l = PushListener(
      loadSites: () async => [site],
      onMessage: (s, m) => got.add(m['id'] as String),
      loadSince: () async => null,
      saveSince: (_) async {},
      open: (key, sealed) async => {'id': 'm1'},
    );
    await l.start();
    for (var i = 0; i < 5; i++) {
      await l.restart(); // toutes les 5 minutes, et à chaque ouverture de l'appli
    }
    await Future<void>.delayed(const Duration(seconds: 2));
    expect(l.loops, 1, reason: 'les relances n\'empilent pas les boucles');
    expect(connections, 1, reason: 'liste des sites inchangée : on garde la connexion');
    expect(got, ['m1']);
    l.stop();
    await server.close(force: true);
  });

  test('une notification par élément : le retour à la normale remplace l\'alerte', () {
    final a = PushService.notificationId('s', {'target': 'processeur', 'recovery': false});
    final b = PushService.notificationId('s', {'target': 'processeur', 'recovery': true});
    expect(a, b);
    expect(a, isNot(PushService.notificationId('s', {'target': 'mémoire'})));
    expect(a, isNot(PushService.notificationId('autre', {'target': 'processeur'})));
    expect(PushService.notificationId('s', {}), isNull);
    expect(a, greaterThanOrEqualTo(10000));
  });
}
