import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigix/screens/home.dart' show demoSite;
import 'package:vigix/screens/logs.dart';

Future<void> _open(WidgetTester tester, {String? host}) async {
  tester.view.physicalSize = const Size(1080, 4000);
  tester.view.devicePixelRatio = 2.5;
  addTearDown(tester.view.reset);
  tester.platformDispatcher.accessibilityFeaturesTestValue = const FakeAccessibilityFeatures(disableAnimations: true);
  addTearDown(tester.platformDispatcher.clearAccessibilityFeaturesTestValue);
  await tester.pumpWidget(
    MaterialApp(
      home: LogsScreen(site: demoSite(), host: host),
    ),
  );
  await tester.pumpAndSettle();
}

Future<void> _close(WidgetTester tester) => tester.pumpWidget(const SizedBox()); // arrête le mode en direct

void main() {
  testWidgets('journaux : lignes regroupées, filtres, détail et contexte', (tester) async {
    await _open(tester);
    // Ouvert sur le résumé : seulement ce qui mérite d'être lu, par catégorie.
    expect(find.byKey(const Key('logs-summary')), findsOneWidget);
    expect(find.text('Sécurité'), findsWidgets);
    expect(find.text('Matériel'), findsWidgets);
    expect(find.textContaining('Transcodage'), findsNothing, reason: 'simple information');
    // Par équipement : le NAS (erreurs disque) parmi les premiers.
    await tester.tap(find.text('Équipements'));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('logs-hosts')), findsOneWidget);
    expect(find.textContaining('erreur'), findsWidgets);
    await tester.tap(find.text('Tout'));
    await tester.pumpAndSettle();
    expect(find.textContaining('lignes'), findsWidgets);
    expect(find.text('Critique'), findsOneWidget); // ligne md2 la plus grave
    expect(find.text('×14'), findsOneWidget); // échecs de connexion regroupés
    expect(find.textContaining('Messages fréquents'), findsOneWidget);

    // Filtre « Critique » : une seule ligne.
    await tester.tap(find.textContaining('Critique  1'));
    await tester.pumpAndSettle();
    expect(find.textContaining('md2 : disque /dev/sdc retiré'), findsOneWidget);
    expect(find.textContaining('Transcodage'), findsNothing);

    // Détail de la ligne puis contexte ± 5 min sur cet hôte.
    await tester.tap(find.textContaining('md2 : disque /dev/sdc retiré'));
    await tester.pumpAndSettle();
    expect(find.text('Grappe'), findsOneWidget);
    await tester.tap(find.text('Voir le contexte (± 5 min)'));
    await tester.pumpAndSettle();
    expect(find.textContaining('Contexte de NAS Synology'), findsOneWidget);
    expect(find.textContaining('ata3.00'), findsOneWidget);
    expect(find.textContaining('Sauvegarde de la VM 104'), findsNothing, reason: 'autre hôte');
    await tester.tap(find.text('Revenir'));
    await tester.pumpAndSettle();
    await _close(tester);
  });

  testWidgets('journaux : recherche libre et ouverture depuis un hôte', (tester) async {
    await _open(tester, host: 'pve');
    expect(find.textContaining('Sauvegarde de la VM 104'), findsOneWidget);
    expect(find.textContaining('ata3.00'), findsNothing);
    await tester.enterText(find.byKey(const Key('logs-search')), 'température');
    await tester.testTextInput.receiveAction(TextInputAction.search);
    await tester.pumpAndSettle();
    expect(find.textContaining('Sauvegarde de la VM 104'), findsNothing);
    expect(find.textContaining('température'), findsWidgets);
    await _close(tester);
  });

  testWidgets('journaux : alerte en cours, un appui montre ses lignes', (tester) async {
    await _open(tester);
    expect(find.text('Échecs de connexion répétés'), findsOneWidget);
    await tester.tap(find.text('Échecs de connexion répétés'));
    await tester.pumpAndSettle();
    expect(find.textContaining('Échec d\'ouverture de session'), findsWidgets);
    expect(find.textContaining('Sauvegarde de la VM 104'), findsNothing, reason: 'filtré sur srv-ad');
    await _close(tester);
  });
}
