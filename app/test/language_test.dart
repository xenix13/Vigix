import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigix/i18n.dart';
import 'package:vigix/main.dart';
import 'package:vigix/screens/home.dart' show demoSite;
import 'package:vigix/store.dart';

Future<void> settle(WidgetTester t) async {
  for (var i = 0; i < 6; i++) {
    await t.pump(const Duration(milliseconds: 300));
  }
}

void main() {
  tearDown(() => appLang.value = 'fr');

  testWidgets('langue : passage en anglais depuis le menu, gardée au redémarrage', (tester) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2.6;
    addTearDown(tester.view.reset);
    FlutterSecureStorage.setMockInitialValues({});
    final store = SiteStore();
    await store.load();
    await store.add(demoSite());
    await tester.pumpWidget(VigixApp(store: store));
    await settle(tester);

    final nav = find.byType(NavigationBar);
    expect(find.descendant(of: nav, matching: find.text('Accueil')), findsOneWidget);

    await tester.tap(find.byTooltip('Menu'));
    await settle(tester);
    await tester.tap(find.text('Langue'));
    await settle(tester);
    await tester.tap(find.byKey(const Key('lang-en')));
    await settle(tester);

    for (final l in ['Home', 'Hosts', 'Map', 'Security', 'Logs']) {
      expect(
        find.descendant(of: nav, matching: find.text(l)),
        findsOneWidget,
        reason: l,
      );
    }
    expect(find.text('Accueil'), findsNothing);

    // Au prochain lancement, l'appli reprend l'anglais.
    appLang.value = 'fr';
    final again = SiteStore();
    await again.load();
    expect(again.language, 'en');
    expect(appLang.value, 'en');

    // « Langue du téléphone » : retour à la langue de l'appareil (ici le français).
    await tester.tap(find.byTooltip('Menu'));
    await settle(tester);
    await tester.tap(find.text('Language'));
    await settle(tester);
    await tester.tap(find.byKey(const Key('lang-')));
    await settle(tester);
    expect(find.descendant(of: nav, matching: find.text('Accueil')), findsOneWidget);
  });

  testWidgets('langue des agents : réglée pour tout le site depuis « Gérer ce site »', (tester) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 2.6;
    addTearDown(tester.view.reset);
    FlutterSecureStorage.setMockInitialValues({});
    final store = SiteStore();
    await store.load();
    await store.add(demoSite());
    await tester.pumpWidget(VigixApp(store: store));
    await settle(tester);

    await tester.tap(find.byTooltip('Menu'));
    await settle(tester);
    await tester.tap(find.text('Gérer ce site'));
    await settle(tester);
    await tester.tap(find.byKey(const Key('site-language')));
    await settle(tester);
    expect(find.byKey(const Key('site-lang-fr')), findsOneWidget);
    await tester.tap(find.byKey(const Key('site-lang-en')));
    await settle(tester);
    expect(find.text('Langue réglée sur tous les agents du site.'), findsOneWidget);
  });
}
