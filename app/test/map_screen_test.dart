import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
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
  testWidgets('vue logique : blocs d\'hôtes, VM en tuiles, conteneurs', (tester) async {
    await _open(tester, height: 4000);
    expect(find.text('pve'), findsOneWidget);
    expect(find.text('srv-docker (100)'), findsOneWidget); // tuile de VM
    expect(find.text('pihole (200)'), findsOneWidget);
    expect(find.text('Box internet'), findsNothing, reason: 'le réseau est dans la vue physique');
    expect(find.text('Téléphone de Julie'), findsNothing);
    // une tuile ouvre la fiche
    await tester.tap(find.text('srv-docker (100)'));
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
    await tester.tap(find.text('Branché sur…'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(RadioListTile<String>, 'Switch bureau'));
    await tester.pumpAndSettle();
    // repli du switch : ce qui y est branché disparaît
    await tester.longPress(find.text('Switch bureau'));
    await tester.pumpAndSettle();
    expect(find.text('Imprimante'), findsNothing);
    expect(find.text('NAS Synology'), findsNothing);
  });

  testWidgets('liste : les deux vues', (tester) async {
    await _open(tester, height: 4000);
    await tester.tap(find.byTooltip('Afficher en liste'));
    await tester.pumpAndSettle();
    expect(find.text('pve'), findsOneWidget);
    expect(find.text('nextcloud'), findsOneWidget);
    await tester.tap(find.text('Physique'));
    await tester.pumpAndSettle();
    expect(find.text('Box internet'), findsOneWidget);
    expect(find.textContaining('lien supposé'), findsOneWidget); // téléphone → borne Wi-Fi
  });
}
