import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigix/api.dart';
import 'package:vigix/models.dart';
import 'package:vigix/push/crypto.dart';
import 'package:vigix/net/pinned_io.dart' show certFingerprint;
import 'package:vigix/screens/agents.dart';
import 'package:vigix/screens/dashboard.dart';
import 'package:vigix/screens/devices.dart';
import 'package:vigix/screens/machines.dart';
import 'package:vigix/site_controller.dart';
import 'package:vigix/store.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:vigix/screens/home.dart' show demoSite;

const fp = 'AB:CD:EF:01:23:45:67:89:AB:CD:EF:01:23:45:67:89:AB:CD:EF:01:23:45:67:89:AB:CD:EF:01:23:45:67:89';

void main() {
  group('appairage', () {
    test('code valide', () {
      final s = Site.fromPairingCode(
        'vigix://pair?u=https%3A%2F%2F192.168.1.10%3A9100&t=abcdefghijklmnopqrstuvwxyz0123&f=${Uri.encodeComponent(fp)}&n=Maison',
      );
      expect(s, isNotNull);
      expect(s!.url, 'https://192.168.1.10:9100');
      expect(s.name, 'Maison');
      expect(s.fingerprint, fp);
    });
    test('adresses de secours lues dans le code', () {
      final s = Site.fromPairingCode(
        'vigix://pair?u=https%3A%2F%2F192.168.1.10%3A9100&a=https%3A%2F%2F100.64.0.12%3A9100%2Cpas-une-url'
        '&t=abcdefghijklmnopqrstuvwxyz0123&f=${Uri.encodeComponent(fp)}',
      )!;
      expect(s.altUrls, ['https://100.64.0.12:9100']);
      expect(s.urls, ['https://192.168.1.10:9100', 'https://100.64.0.12:9100']);
      expect(Site.fromJson(s.toJson()).altUrls, s.altUrls);
    });
    test('codes invalides refusés', () {
      expect(Site.fromPairingCode('https://exemple.fr'), isNull);
      expect(Site.fromPairingCode('vigix://pair?u=http://x&t=court&f=AB'), isNull);
    });
    test('empreinte normalisée', () {
      expect(normalizeFingerprint(fp.replaceAll(':', '').toLowerCase()), fp);
    });
    test('empreinte d\'un certificat = SHA-256 de son DER, comme côté Go', () {
      expect(
        certFingerprint([1, 2, 3]),
        '03:90:58:C6:F2:C0:CB:49:2C:53:3B:0A:4D:14:EF:77:CC:0F:78:AB:CC:CE:D5:28:7D:84:A1:A2:01:1C:FB:81',
      );
    });
  });

  group('notifications chiffrées', () {
    test('un message chiffré par le hub (Go) se déchiffre dans l\'appli', () async {
      const key = 'N9oDw5mGhUjroifka7dS999BGFwRxvMf4e00Z3TBK0c';
      const sealed =
          'lx_ebk9k2-91gTzS1U-xmDMQPySYgwLnlRnjah7w5IrbfRdOQQQ4d1c_OrzYD7IHJ7PiOobQHAI1U5WvFq6cWM_1uCpw1Hth8j3seHgdQJ1iyd__LeZvxytvqQ7eJgtl0GxClzLiAlhWiJh0TAHy9nH_s7BGmW_uLPqvUk2ulvZ0rIaldA_Bn5F9wis2yg5AnMMfm3czhcLOGiLIDTsH8XeUh10ojgJ5vMKff75u7U4Ou5CX0fs';
      final m = await openSealed(key, sealed);
      expect(m, isNotNull);
      expect(m!['target'], 'NAS');
      expect(m['status'], 'critical');
      expect(m['title'], '[Maison] 🔴 NAS : problème critique');
      expect(await openSealed('AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA', sealed), isNull, reason: 'autre clé');
      expect(await openSealed(key, 'pas-un-message'), isNull);
    });
    test('canal de notifications lu dans le QR code', () {
      final s = Site.fromPairingCode(
        'vigix://pair?u=https%3A%2F%2F192.168.1.10%3A9100&t=abcdefghijklmnopqrstuvwxyz0123'
        '&f=${Uri.encodeComponent(fp)}&ps=https%3A%2F%2Fntfy.sh&pt=vgx-abc&pk=N9oDw5mGhUjroifka7dS999BGFwRxvMf4e00Z3TBK0c',
      )!;
      expect(s.hasPush, isTrue);
      expect(s.pushServer, 'https://ntfy.sh');
      expect(Site.fromJson(s.toJson()).pushKey, s.pushKey);
    });
  });

  group('état', () {
    test('le pire état l\'emporte', () async {
      final s = await VigixApi(demoSite()).status();
      expect(s.worst, Status.critical);
      expect(s.count(Status.critical), 2); // le téléphone éteint (sans alerte) ne compte pas
    });
    test('préfixe machine retiré', () {
      const r = Result(
        check: 'docker',
        target: '[srv-docker] plex',
        status: Status.ok,
        message: '',
        labels: {'agent': 'srv-docker'},
      );
      expect(r.shortTarget, 'plex');
      expect(r.agentOr('pve'), 'srv-docker');
    });
  });

  testWidgets('tableau de bord en démo : résumé, problèmes, machines', (tester) async {
    await tester.binding.setSurfaceSize(const Size(420, 3200));
    final ctrl = SiteController(demoSite());
    addTearDown(ctrl.dispose);
    final opened = <int>[];
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: DashboardView(ctrl: ctrl, onOpenTab: opened.add),
        ),
      ),
    );
    await tester.pumpAndSettle();
    // Sécurité et journaux visibles dès l'accueil (démo : un conflit d'adresse ; nouveaux appareils pour info).
    expect(find.text('Sécurité'), findsOneWidget);
    expect(find.text('point à vérifier'), findsOneWidget);
    expect(find.text('Journaux'), findsOneWidget);
    await tester.tap(find.text('Sécurité'));
    await tester.tap(find.text('Journaux'));
    expect(opened, [4, 5]);
    expect(find.text('2 problèmes critiques'), findsOneWidget);
    expect(find.text('À traiter'), findsOneWidget);
    expect(find.text('nextcloud'), findsOneWidget);
    expect(find.text('srv-docker'), findsOneWidget);
    expect(find.text('Historique'), findsOneWidget); // derniers incidents, avant les hôtes
    expect(find.text('Appareils'), findsOneWidget);
    expect(find.text('7/9'), findsOneWidget); // appareils en ligne
  });

  testWidgets('fiche machine : graphiques et onglet État', (tester) async {
    await tester.binding.setSurfaceSize(const Size(420, 1600));
    final ctrl = SiteController(demoSite());
    addTearDown(ctrl.dispose);
    await ctrl.refresh();
    final hub = ctrl.machines.first;
    await tester.pumpWidget(
      MaterialApp(
        home: MachineScreen(machine: hub, ctrl: ctrl),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Processeur'), findsOneWidget);
    expect(find.text('Mémoire'), findsOneWidget);
    await tester.tap(find.text('État'));
    await tester.pumpAndSettle();
    expect(find.text('Proxmox'), findsOneWidget);
  });

  testWidgets('appareils : recherche et filtre', (tester) async {
    final ctrl = SiteController(demoSite());
    addTearDown(ctrl.dispose);
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(body: DevicesView(ctrl: ctrl)),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Imprimante'), findsOneWidget);
    await tester.tap(find.textContaining('Hors ligne'));
    await tester.pumpAndSettle();
    expect(find.text('Imprimante'), findsNothing);
    expect(find.text('NAS Synology'), findsOneWidget);
  });

  group('alertes et personnalisation', () {
    setUp(() => FlutterSecureStorage.setMockInitialValues({}));

    test('couper les alertes retire l\'élément de « À traiter » et du résumé', () async {
      final ctrl = SiteController(demoSite());
      addTearDown(ctrl.dispose);
      await ctrl.refresh();
      final phone = ctrl.devices.firstWhere((d) => d.shortTarget == 'Téléphone de Julie');
      expect(phone.muted, isTrue, reason: 'téléphone sans alerte dans la démo');
      expect(ctrl.problems.any((p) => p.key == phone.key), isFalse);
      expect(ctrl.status!.count(Status.critical), 2, reason: 'le téléphone éteint ne compte pas');

      final nas = ctrl.problems.firstWhere((p) => p.shortTarget == 'NAS Synology');
      await ctrl.setAlert(nas, false);
      expect(ctrl.problems.any((p) => p.key == nas.key), isFalse);
      await ctrl.refresh(); // le réglage tient après rechargement
      expect(ctrl.devices.firstWhere((d) => d.key == nas.key).muted, isTrue);
      await ctrl.setAlert(nas, true);
      expect(ctrl.problems.any((p) => p.key == nas.key), isTrue);
    });

    test('épingler et masquer une section', () async {
      final store = SiteStore();
      await store.load();
      final site = demoSite();
      await store.add(site);
      final ctrl = SiteController(site, store);
      addTearDown(ctrl.dispose);
      await ctrl.refresh();
      final cpu = ctrl.status!.results.firstWhere((r) => r.target == 'cpu');
      await ctrl.togglePin(cpu);
      expect(ctrl.pinned.map((r) => r.key), [cpu.key]);
      await ctrl.toggleSection('machines');
      expect(ctrl.sectionVisible('machines'), isFalse);
      final reloaded = SiteStore();
      await reloaded.load();
      expect(reloaded.pins(site), [cpu.key], reason: 'épinglés conservés');
    });
  });

  testWidgets('agents en démo : valider une demande', (tester) async {
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(body: AgentsView(site: demoSite())),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Demandes à valider'), findsOneWidget);
    await tester.tap(find.text('Valider'));
    await tester.pumpAndSettle();
    expect(find.text('Demandes à valider'), findsNothing);
    expect(find.text('srv-rds'), findsOneWidget);
  });

  testWidgets('pile en démo : maître, secours, bascule', (tester) async {
    tester.view.physicalSize = const Size(1080, 4000);
    tester.view.devicePixelRatio = 2.5;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(body: AgentsView(site: demoSite())),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Pile'), findsOneWidget);
    expect(find.textContaining('Maître · priorité 200'), findsOneWidget);
    expect(find.textContaining('Secours · priorité 100'), findsNWidgets(2));
    await tester.tap(find.text('Basculer maintenant'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Basculer'));
    await tester.pumpAndSettle();
    expect(find.text('Relève en cours'), findsOneWidget);
    expect(find.text('srv-docker  · répond à l\'appli'), findsOneWidget);
    // remise en état pour les autres tests
    await VigixApi(demoSite()).switchover();
  });
}
