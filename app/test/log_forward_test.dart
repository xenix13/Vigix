import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigix/models.dart';
import 'package:vigix/screens/home.dart' show demoSite;
import 'package:vigix/screens/log_forward.dart';

void main() {
  testWidgets('Graylog : activer, régler, enregistrer pour tout le site, puis arrêter', (tester) async {
    tester.view.physicalSize = const Size(1080, 3000);
    tester.view.devicePixelRatio = 2.6;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(MaterialApp(home: LogForwardScreen(site: demoSite())));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('forward-host')), findsNothing, reason: 'coupé au départ');

    await tester.tap(find.text('Envoyer les journaux vers Graylog'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const Key('forward-host')), 'graylog.lan');
    await tester.tap(find.text('TCP'));
    await tester.pumpAndSettle();
    expect(find.textContaining('GELF TCP'), findsOneWidget);
    await tester.tap(find.byKey(const Key('forward-save')));
    await tester.pumpAndSettle();
    expect(find.text('Envoi vers Graylog réglé sur tous les agents du site.'), findsOneWidget);
    expect(find.text('Hub'), findsOneWidget);
    expect(find.text('nas'), findsOneWidget);
    expect(find.textContaining('1284 lignes envoyées'), findsOneWidget);

    // Réouverture : le réglage est relu.
    await tester.pumpWidget(
      MaterialApp(
        home: LogForwardScreen(key: UniqueKey(), site: demoSite()),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.widgetWithText(TextField, 'graylog.lan'), findsOneWidget);

    await tester.tap(find.text('Envoyer les journaux vers Graylog'));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('forward-save')));
    await tester.pumpAndSettle();
    expect(find.text('Envoi arrêté'), findsWidgets, reason: 'hub et agents : arrêté');
    expect(find.byKey(const Key('forward-host')), findsNothing);
  });

  test('ForwardView.fromJson', () {
    final v = ForwardView.fromJson({
      'config': {'host': 'g', 'protocol': 'tls', 'min_level': 'erreur'},
      'sent': 3,
      'agents': [
        {'host': 'nas', 'error': 'pas de réponse'},
      ],
    });
    expect([v.hub.config!.port, v.hub.config!.protocol, v.hub.sent], [12201, 'tls', 3]);
    expect(v.agents.single.$3, 'pas de réponse');
  });
}
