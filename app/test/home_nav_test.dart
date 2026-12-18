import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigix/screens/home.dart';
import 'package:vigix/models.dart';
import 'package:vigix/store.dart';

/// L'accueil a des animations continues (points des flux, voyant « en direct ») :
/// on avance le temps au lieu d'attendre qu'il soit immobile.
Future<void> settle(WidgetTester t) async {
  for (var i = 0; i < 6; i++) {
    await t.pump(const Duration(milliseconds: 300));
  }
}

void main() {
  testWidgets('navigation : Sécurité et Journaux en onglets, appareils avec les hôtes, pile dans le menu', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2.6;
    addTearDown(tester.view.reset);
    FlutterSecureStorage.setMockInitialValues({});
    final store = SiteStore();
    await store.load();
    await store.add(demoSite());
    await tester.pumpWidget(MaterialApp(home: HomeScreen(store: store)));
    await settle(tester);

    // Diagnostic : le NAS de la démo ne répond plus, la cause probable s'affiche.
    expect(find.byKey(const Key('diagnostic')), findsOneWidget);
    expect(find.textContaining('NAS Synology ne répond plus depuis'), findsOneWidget);

    final nav = find.byType(NavigationBar);
    for (final l in ['Accueil', 'Hôtes', 'Carte', 'Sécurité', 'Journaux']) {
      expect(
        find.descendant(of: nav, matching: find.text(l)),
        findsOneWidget,
        reason: l,
      );
    }
    expect(find.descendant(of: nav, matching: find.text('Pile')), findsNothing);
    // Pastilles : 1 problème de sécurité (les nouveaux appareils ne comptent pas), 1 alerte de journaux.
    expect(find.descendant(of: nav, matching: find.text('1')), findsNWidgets(2));

    await tester.tap(find.descendant(of: nav, matching: find.text('Sécurité')));
    await settle(tester);
    expect(find.text('1 point à vérifier'), findsOneWidget);

    await tester.tap(find.descendant(of: nav, matching: find.text('Journaux')));
    await settle(tester);
    expect(find.byKey(const Key('logs-search')), findsOneWidget);

    await tester.tap(find.descendant(of: nav, matching: find.text('Hôtes')));
    await settle(tester);
    await tester.tap(find.widgetWithText(SegmentedButton<int>, 'Appareils'));
    await settle(tester);

    // Pile : depuis le menu latéral.
    await tester.tap(find.byTooltip('Menu'));
    await settle(tester);
    await tester.tap(find.text('Agents et mises à jour'));
    await settle(tester);
    expect(find.widgetWithText(AppBar, 'Agents et mises à jour'), findsOneWidget);
  });

  test('recherche de site : nom ou adresse, sans accents, site courant en tête', () {
    Site site(String id, String name, String url) => Site(id: id, name: name, url: url, token: '', fingerprint: '');
    final sites = [
      site('1', 'Mairie de Gémenos', 'https://10.1.0.5:9100'),
      site('2', 'Cabinet Durand', 'https://192.168.13.9:9100'),
      site('3', 'GIP', 'https://192.168.13.10:9100'),
      site('4', 'Écoles', 'https://10.2.0.5:9100'),
    ];
    expect(filterSites(sites, 'gemenos', '').map((s) => s.id), ['1']);
    expect(filterSites(sites, 'ECOLE', '').map((s) => s.id), ['4']);
    expect(filterSites(sites, '192.168.13', '').map((s) => s.id), ['2', '3']);
    expect(filterSites(sites, '', '3').first.id, '3');
    expect(filterSites(sites, 'zzz', ''), isEmpty);
  });

  testWidgets('changer de site : sélecteur avec recherche', (tester) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2.6;
    addTearDown(tester.view.reset);
    FlutterSecureStorage.setMockInitialValues({});
    final store = SiteStore();
    await store.load();
    for (final (i, n) in ['Maison (démo)', 'Cabinet Durand', 'Mairie de Gémenos', 'Écoles'].indexed) {
      await store.add(Site(id: 'demo-$i', name: n, url: 'https://demo.vigix', token: '', fingerprint: '', demo: true));
    }
    await store.select(store.sites.first);
    await tester.pumpWidget(MaterialApp(home: HomeScreen(store: store)));
    await settle(tester);

    await tester.tap(find.text('Maison (démo)'));
    await settle(tester);
    expect(find.text('Sites (4)'), findsOneWidget);
    await tester.enterText(find.byKey(const Key('site-search')), 'gemenos');
    await settle(tester);
    expect(find.text('Cabinet Durand'), findsNothing);
    await tester.tap(find.text('Mairie de Gémenos'));
    await settle(tester);
    expect(store.current!.name, 'Mairie de Gémenos');
    expect(find.text('Mairie de Gémenos'), findsOneWidget, reason: 'titre de la barre');
  });

  testWidgets('sauvegardes : depuis le menu du site, anomalies et historique', (tester) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2.6;
    addTearDown(tester.view.reset);
    FlutterSecureStorage.setMockInitialValues({});
    final store = SiteStore();
    await store.load();
    await store.add(demoSite());
    await tester.pumpWidget(MaterialApp(home: HomeScreen(store: store)));
    await settle(tester);

    await tester.tap(find.byTooltip('Menu'));
    await settle(tester);
    await tester.tap(find.text('Sauvegardes'));
    await settle(tester);
    expect(find.text('2 sauvegardes sur 4 à vérifier.'), findsOneWidget);
    expect(find.textContaining('taille anormalement faible (2,1 Go'), findsOneWidget);

    await tester.tap(find.text('Sauvegarde « NAS vers OVH »'));
    await settle(tester);
    expect(find.text('90 derniers jours'), findsOneWidget);
    expect(find.text('Échecs depuis'), findsOneWidget);
  });

  testWidgets('rapports mensuels : mois en cours, mois écoulé, envoi', (tester) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2.6;
    addTearDown(tester.view.reset);
    FlutterSecureStorage.setMockInitialValues({});
    final store = SiteStore();
    await store.load();
    await store.add(demoSite());
    await tester.pumpWidget(MaterialApp(home: HomeScreen(store: store)));
    await settle(tester);

    await tester.tap(find.byTooltip('Menu'));
    await settle(tester);
    await tester.tap(find.text('Rapports'));
    await settle(tester);
    expect(find.textContaining('(en cours)'), findsWidgets);
    expect(find.text('99,81 %'), findsOneWidget);
    expect(find.textContaining('cause probable : Switch bureau'), findsOneWidget);

    await tester.ensureVisible(find.byType(ChoiceChip).last);
    await tester.tap(find.byType(ChoiceChip).last);
    await settle(tester);
    expect(find.text('99,62 %'), findsOneWidget);
    expect(find.textContaining('Envoyé par e-mail le'), findsOneWidget);

    await tester.tap(find.byKey(const Key('report-send')));
    await settle(tester);
    expect(find.textContaining('envoyé par e-mail.'), findsOneWidget);
  });

  testWidgets('historique : aperçu sur l\'accueil, coupures avec leurs heures', (tester) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2.6;
    addTearDown(tester.view.reset);
    FlutterSecureStorage.setMockInitialValues({});
    final store = SiteStore();
    await store.load();
    await store.add(demoSite());
    await tester.pumpWidget(MaterialApp(home: HomeScreen(store: store)));
    await settle(tester);

    await tester.scrollUntilVisible(
      find.byKey(const Key('history-all')),
      300,
      scrollable: find.byType(Scrollable).first,
    );
    await settle(tester);
    expect(find.textContaining('En cours depuis'), findsOneWidget); // le NAS de la démo
    await tester.tap(find.byKey(const Key('history-all')));
    await settle(tester);
    expect(find.text('Historique'), findsOneWidget);
    expect(find.textContaining(RegExp(r'^Coupure de \d\d h \d\d à \d\d h \d\d · 33 min')), findsOneWidget);
    expect(find.textContaining('coupures ('), findsOneWidget);
  });
}
