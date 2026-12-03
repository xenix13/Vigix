import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigix/models.dart';
import 'package:vigix/screens/home.dart' show demoSite;
import 'package:vigix/screens/security.dart';

void main() {
  testWidgets('sécurité : points à traiter, contrôles, appareils, reconnaissance', (tester) async {
    tester.view.physicalSize = const Size(1080, 5000);
    tester.view.devicePixelRatio = 2.5;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(MaterialApp(home: SecurityScreen(site: demoSite())));
    await tester.pumpAndSettle();

    // Un vrai problème (conflit d'adresse) ; les nouveaux appareils ne sont qu'une information.
    expect(find.text('1 point à vérifier'), findsOneWidget);
    expect(find.text('Conflit d\'adresse 192.168.1.50'), findsNWidgets(2)); // à traiter + contrôle « Adresses IP »
    expect(find.text('Nouveaux appareils'), findsOneWidget);
    expect(find.textContaining('Pour information'), findsOneWidget);
    expect(find.text('Serveur DHCP'), findsOneWidget);
    expect(find.text('Toujours le même appareil'), findsOneWidget);
    expect(find.text('Récents (2)'), findsOneWidget); // arrivés depuis moins de 7 jours
    expect(find.text('Nouveau'), findsNWidgets(2));

    await tester.tap(find.byTooltip('C\'est à moi').first);
    await tester.pumpAndSettle();
    expect(find.text('Nouveau'), findsOneWidget);
    expect(find.text('1 point à vérifier'), findsOneWidget, reason: 'le conflit reste');

    await tester.tap(find.text('Tous (10)'));
    await tester.pumpAndSettle();
    expect(find.text('Synology'), findsOneWidget);
  });

  test('ProtectView.fromJson', () {
    final v = ProtectView.fromJson({
      'enabled': true,
      'learning_until': '2026-12-04T10:00:00Z',
      'devices': [
        {
          'mac': 'aa:bb',
          'ips': ['192.168.1.5'],
          'first': 1764000000,
          'last': 1764003600,
          'private': true,
        },
      ],
    });
    expect(v.enabled, isTrue);
    expect(v.learningUntil, isNotNull);
    expect(v.devices.single.ip, '192.168.1.5');
    expect(v.devices.single.private, isTrue);
    expect(v.devices.single.last.difference(v.devices.single.first), const Duration(hours: 1));
  });
}
