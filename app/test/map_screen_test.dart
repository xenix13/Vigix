import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigix/screens/home.dart' show demoSite;
import 'package:vigix/screens/map.dart';
import 'package:vigix/site_controller.dart';

void main() {
  testWidgets('carte en démo : logique, physique, branché sur', (tester) async {
    tester.view.physicalSize = const Size(1080, 4000);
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
    // dessin par défaut
    expect(find.byType(InteractiveViewer), findsOneWidget);
    expect(find.text('VM srv-docker (100)'), findsOneWidget);
    await tester.tap(find.byTooltip('Afficher en liste'));
    await tester.pumpAndSettle();

    expect(find.text('Box internet'), findsOneWidget);
    expect(find.text('VM srv-docker (100)'), findsOneWidget);
    expect(find.text('nextcloud'), findsOneWidget);
    expect(find.text('Serveurs et services'), findsOneWidget);

    await tester.tap(find.text('Physique'));
    await tester.pumpAndSettle();
    expect(find.text('VM srv-docker (100)'), findsNothing);
    expect(find.textContaining('lien supposé'), findsOneWidget); // téléphone → borne Wi-Fi

    // L'imprimante passe sur le switch du bureau.
    await tester.tap(find.text('Imprimante'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Branché sur…'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(RadioListTile<String>, 'Switch bureau'));
    await tester.pumpAndSettle();
    final ys = tester.getTopLeft(find.text('Switch bureau')).dy;
    final yi = tester.getTopLeft(find.text('Imprimante')).dy;
    final yn = tester.getTopLeft(find.text('NAS Synology')).dy;
    expect(yi > ys && yn > ys, isTrue, reason: 'rangés sous le switch');

    // Repli d'une branche.
    await tester.tap(find.byTooltip('Replier').first);
    await tester.pumpAndSettle();
    expect(find.text('Switch bureau'), findsNothing);
  });

  testWidgets('carte dessinée : détails, repli, Wi-Fi', (tester) async {
    tester.view.physicalSize = const Size(1080, 2340);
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
    expect(find.text('nextcloud'), findsOneWidget);
    // repli de pve par appui long : ses VM disparaissent, un badge apparaît
    await tester.longPress(find.text('pve'));
    await tester.pumpAndSettle();
    expect(find.text('nextcloud'), findsNothing);
    expect(find.textContaining('+'), findsWidgets);
    // fiche d'un appareil
    await tester.tap(find.text('Physique'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Imprimante'));
    await tester.pumpAndSettle();
    expect(find.text('Branché sur…'), findsOneWidget);
    expect(find.text('Brother'), findsOneWidget);
  });
}
