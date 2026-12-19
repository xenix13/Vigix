import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigix/demo.dart';
import 'package:vigix/screens/home.dart' show demoSite;
import 'package:vigix/screens/map.dart';
import 'package:vigix/site_controller.dart';

Future<SiteController> _open(WidgetTester tester, {double height = 2340}) async {
  tester.view.physicalSize = Size(1080, height);
  tester.view.devicePixelRatio = 2.5;
  addTearDown(tester.view.reset);
  // carte animée en continu : animations coupées pour que pumpAndSettle s'arrête
  tester.platformDispatcher.accessibilityFeaturesTestValue = const FakeAccessibilityFeatures(disableAnimations: true);
  addTearDown(tester.platformDispatcher.clearAccessibilityFeaturesTestValue);
  final ctrl = SiteController(demoSite());
  addTearDown(ctrl.dispose);
  await tester.pumpWidget(
    MaterialApp(
      home: Scaffold(body: MapView(ctrl: ctrl)),
    ),
  );
  await tester.pumpAndSettle();
  return ctrl;
}

void main() {
  testWidgets('vue logique : topologie des hôtes, conteneurs repliés puis ouverts', (tester) async {
    await _open(tester);
    expect(find.byType(InteractiveViewer), findsOneWidget);
    expect(find.text('pve'), findsOneWidget);
    expect(find.text('VM srv-docker (100)'), findsOneWidget);
    expect(find.text('Box internet'), findsNothing, reason: 'le réseau est dans la vue physique');
    expect(find.text('nextcloud'), findsNothing, reason: 'conteneurs repliés par défaut');
    await tester.tap(find.text('VM srv-docker (100)'));
    await tester.pumpAndSettle();
    expect(find.text('nextcloud'), findsOneWidget);
    // appui long : la fiche de la VM
    await tester.longPress(find.text('VM srv-docker (100)'));
    await tester.pumpAndSettle();
    expect(find.text('Ouvrir la machine'), findsOneWidget);
  });

  testWidgets('vue physique dessinée : arbre, repli, branché sur', (tester) async {
    await _open(tester);
    await tester.tap(find.text('Physique'));
    await tester.pumpAndSettle();
    expect(find.byType(InteractiveViewer), findsOneWidget);
    expect(find.text('Box internet'), findsOneWidget);
    expect(find.text('VM srv-docker (100)'), findsNothing, reason: 'les VM ne sont pas du matériel');
    // fiche d'un appareil
    await tester.tap(find.text('Imprimante'));
    await tester.pumpAndSettle();
    expect(find.text('Branché sur…'), findsOneWidget);
    expect(find.text('Brother'), findsOneWidget);
    expect(find.text('Trafic en ce moment'), findsOneWidget, reason: 'le trafic est dans la même fiche');
    await tester.tap(find.text('Branché sur…'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(RadioListTile<String>, 'Switch bureau'));
    await tester.pumpAndSettle();
    expect(find.text('Trafic en ce moment'), findsNothing, reason: 'fiche refermée après le choix');
  });

  testWidgets('liste : les deux vues', (tester) async {
    await _open(tester, height: 4000);
    await tester.tap(find.byTooltip('Afficher en liste'));
    await tester.pumpAndSettle();
    expect(find.text('pve'), findsOneWidget);
    expect(find.text('nextcloud'), findsNothing); // conteneurs repliés, comme sur le dessin
    while (find.byTooltip('Déplier').evaluate().isNotEmpty) {
      await tester.tap(find.byTooltip('Déplier').first);
      await tester.pumpAndSettle();
    }
    expect(find.text('nextcloud'), findsOneWidget);
    await tester.tap(find.text('Physique'));
    await tester.pumpAndSettle();
    expect(find.text('Box internet'), findsOneWidget);
    expect(find.textContaining('lien supposé'), findsOneWidget); // téléphone → borne Wi-Fi
  });

  testWidgets('réorganiser : un appareil glissé sur un switch y est branché, « Annuler » le remet', (tester) async {
    await _open(tester);
    await tester.tap(find.text('Physique'));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('map-edit')));
    await tester.pumpAndSettle();
    expect(find.textContaining('Maintiens un appareil'), findsOneWidget);

    Future<void> drag(String from, String to) async {
      final g = await tester.startGesture(tester.getCenter(find.text(from)));
      await tester.pump(const Duration(milliseconds: 400)); // appui long
      await g.moveTo(tester.getCenter(find.text(to)));
      await tester.pump();
      await tester.pump();
      await g.up();
      await tester.pumpAndSettle();
    }

    // Le switch voit l'imprimante (SNMP) : elle est dessus. On la rebranche sur la box.
    await drag('Imprimante', 'Box internet');
    expect(find.text('« Imprimante » branché sur Box internet.'), findsOneWidget);
    expect(
      ((Demo.call('GET', '/api/map') as Map)['uplinks'] as Map)['Imprimante'],
      isNotNull,
      reason: 'l\'emporte sur le lien SNMP',
    );
    await tester.tap(find.text('Annuler'));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('map-edit-done')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('map-edit')), findsOneWidget);
  });
}
