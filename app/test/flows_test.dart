import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigix/demo.dart';
import 'package:vigix/models.dart';
import 'package:vigix/screens/flows.dart';
import 'package:vigix/screens/globe.dart';
import 'package:vigix/screens/home.dart' show demoSite;
import 'package:vigix/screens/map.dart';
import 'package:vigix/site_controller.dart';
import 'package:vigix/topology.dart';

void main() {
  test('beaucoup d\'appareils sur un téléphone : plusieurs rangées lisibles', () {
    final internet = MapNode('Internet', NodeKind.site);
    final box = MapNode('livebox', NodeKind.gateway);
    internet.children.add(box);
    for (var i = 0; i < 20; i++) {
      box.children.add(MapNode('appareil-$i', NodeKind.device));
    }
    final topo = Topology.from(SiteStatus.fromJson(Demo.call('GET', '/api/status') as Map<String, dynamic>));
    const open = {'livebox · Postes et objets'}; // groupe déplié par l'utilisateur
    final net = FlowNetwork.build(internet, topo, const FlowView(), width: 390, open: open);
    final devs = net.nodes.where((n) => n.node.id.startsWith('appareil')).toList();
    expect(net.size.width, lessThanOrEqualTo(390), reason: 'tient en largeur, sans réduction');
    final rows = devs.map((n) => n.pos.dy).toSet();
    expect(rows.length, 7, reason: '3 par rangée, à côté du couloir du groupe');
    for (final n in devs) {
      expect(n.pos.dx - n.gutter!, greaterThan(FlowNetwork.slot / 2 - 1), reason: 'couloir à gauche, hors des noms');
    }
    // Sans contrainte de largeur (tablette, PC) : une seule rangée.
    expect(
      FlowNetwork.build(
        internet,
        topo,
        const FlowView(),
        open: open,
      ).nodes.where((n) => n.node.id.startsWith('appareil')).map((n) => n.pos.dy).toSet().length,
      1,
    );
  });

  test('beaucoup de postes : un seul point replié, qui reçoit leur trafic et montre leurs alertes', () {
    MapNode tree() {
      final internet = MapNode('Internet', NodeKind.site);
      final box = MapNode('box', NodeKind.gateway);
      internet.children.add(box);
      for (var i = 0; i < 30; i++) {
        box.children.add(
          MapNode('poste-$i', NodeKind.device, status: i == 7 ? Status.warning : Status.ok)
            ..ip = '192.168.13.${100 + i}',
        );
      }
      return internet;
    }

    final topo = Topology.from(SiteStatus.fromJson(Demo.call('GET', '/api/status') as Map<String, dynamic>));
    const view = FlowView(pairs: [FlowPair('8.8.8.8', '192.168.13.107', 1e6, 1e4)]);
    final net = FlowNetwork.build(tree(), topo, view, width: 390);
    expect(net.nodes.where((n) => n.node.id.startsWith('poste')), isEmpty, reason: 'repliés');
    final g = net.nodes.singleWhere((n) => n.node.kind == NodeKind.group);
    expect(g.folded, isTrue);
    expect(g.node.label, 'Postes et objets (30)');
    expect(g.rx, 1e6, reason: 'le trafic d\'un poste arrive au groupe');
    expect(g.node.worst, Status.warning, reason: 'le poste en alerte colore le groupe');
    expect(net.size.height, lessThan(400), reason: 'la carte reste courte');

    final opened = FlowNetwork.build(tree(), topo, view, width: 390, open: {g.node.id});
    expect(opened.nodes.where((n) => n.node.id.startsWith('poste')).length, 30);
    expect(opened.nodes.firstWhere((n) => n.node.id == 'poste-7').rx, 1e6);
  });

  test('débits posés sur le bon chemin de la carte', () {
    final status = SiteStatus.fromJson(Demo.call('GET', '/api/status') as Map<String, dynamic>);
    final topo = Topology.from(status);
    expect(topo.ipOwner['192.168.1.20'], 'pve', reason: 'une VM est rangée sous son hyperviseur');
    expect(topo.ipName['192.168.1.20'], 'srv-docker');
    final view = FlowView(
      pairs: const [
        FlowPair('155.133.248.10', '192.168.1.70', 1e6, 2e4), // Internet → poste de Marc
        FlowPair('192.168.1.20', '192.168.1.70', 5e5, 0), // VM sur pve → poste de Marc
      ],
      names: const {'155.133.248.10': 'cache8-par1.steamcontent.com'},
    );
    final net = FlowNetwork.build(topo.physical(const {'Poste de Marc': 'Switch bureau'}), topo, view);
    FlowNode node(String id) => net.nodes.firstWhere((n) => n.node.id == id);
    final marc = node('Poste de Marc'), sw = node('Switch bureau'), box = node('Box internet'), pve = node('pve');
    expect(marc.down, 1.5e6, reason: 'tout ce qu\'il reçoit descend vers lui');
    expect(marc.rx, 1.5e6);
    expect(sw.down, 1.5e6, reason: 'Internet et pve passent par le switch du bureau');
    expect(box.down, 1e6, reason: 'seul le trafic Internet descend de la box');
    expect(box.up, 2e4);
    expect(pve.up, 5e5, reason: 'pve envoie vers le poste');
    expect(pve.tx, 5e5);
    expect(net.localRate, 5e5);
    expect(net.nameOf('155.133.248.10'), 'steamcontent.com');
    expect(net.nameOf('192.168.1.20'), 'srv-docker');
    expect(net.pairsOf(pve).length, 1);
  });

  test('adresses publiques', () {
    for (final (ip, pub) in [
      ('8.8.8.8', true),
      ('192.168.1.1', false),
      ('10.1.2.3', false),
      ('172.20.0.1', false),
      ('100.80.0.1', false),
      ('2a01:e0a::1', true),
      ('fd00::1', false),
    ]) {
      expect(isPublicIp(ip), pub, reason: ip);
    }
    expect(formatRate(3e6), '24 Mb/s');
    expect(formatRate(1.1e5), '880 kb/s');
  });

  testWidgets('onglet Carte → Physique (avec flux) : carte, débits, qui parle à qui, fiche', (tester) async {
    tester.view.physicalSize = const Size(1080, 4200);
    tester.view.devicePixelRatio = 2.5;
    addTearDown(tester.view.reset);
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
    await tester.tap(find.text('Physique'));
    await tester.pumpAndSettle();
    expect(find.text('Qui parle à qui'), findsOneWidget);
    expect(find.text('Internet ↓'), findsOneWidget);
    expect(find.textContaining('Poste de Marc  ⇄  steamcontent.com'), findsWidgets);
    expect(find.textContaining('NetFlow 192.168.1.1'), findsOneWidget);
    await tester.tap(find.text('Poste de Marc').first);
    await tester.pumpAndSettle();
    expect(find.text('Reçoit'), findsOneWidget);
    await tester.pumpWidget(const SizedBox());
  });

  test('globe : terres et étiquettes', () {
    final land = landPoints();
    expect(land.length, greaterThan(1500));
    for (final v in land.take(50)) {
      expect((v[0] * v[0] + v[1] * v[1] + v[2] * v[2] - 1).abs(), lessThan(1e-9));
    }
    const p = GeoPoint(ip: '1.2.3.4', lat: 0, lon: 0, org: 'Netflix Streaming Services Inc.', city: 'Amsterdam');
    expect(p.label, 'Netflix Streaming Services');
    expect(const GeoPoint(ip: '1.2.3.4', lat: 0, lon: 0, name: 'a.b.c').label, 'a.b.c');
  });

  testWidgets('onglet Carte → Monde : globe, adresses repérées, fiche', (tester) async {
    tester.view.physicalSize = const Size(1080, 5200);
    tester.view.devicePixelRatio = 2.5;
    addTearDown(tester.view.reset);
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
    await tester.tap(find.text('Monde'));
    await tester.pumpAndSettle();
    expect(find.text('Adresses publiques repérées'), findsOneWidget);
    expect(find.text('11'), findsOneWidget); // 9 situées + 2 inconnues
    expect(find.textContaining('Valve'), findsWidgets);
    expect(find.textContaining('DB-IP'), findsOneWidget);
    await tester.tap(find.textContaining('OVH').first);
    await tester.pumpAndSettle();
    expect(find.textContaining('Beauharnois, Canada'), findsOneWidget);
    expect(find.textContaining('Échange surtout avec pve'), findsOneWidget);
    // Filtre : les sortants seulement (Plex à distance, sauvegarde OVH…).
    await tester.tap(find.text('Sortants'));
    await tester.pumpAndSettle();
    expect(find.textContaining('Valve'), findsNothing);
    await tester.pumpWidget(const SizedBox());
  });

  test('points : partent au rythme du débit, finissent leur course quand le flux s\'arrête', () {
    final lane = FlowLane();
    const len = 240.0; // 2 s de trajet à 120 px/s
    void run(double rate, double secs) {
      for (var t = 0.0; t < secs; t += 1 / 60) {
        lane.update(rate, 1 / 60, len);
      }
    }

    run(2e6, 3); // 16 Mb/s
    expect(lane.dots, isNotEmpty);
    final before = lane.dots.length;
    // Flux coupé : plus aucun point créé, ceux en route avancent jusqu'au bout.
    lane.update(0, 1 / 60, len);
    expect(lane.dots.length, lessThanOrEqualTo(before));
    expect(lane.dots, isNotEmpty, reason: 'rien ne disparaît d\'un coup');
    run(0, 1);
    final mid = lane.shown;
    expect(mid, greaterThan(0), reason: 'débit affiché qui redescend en douceur');
    run(0, 12);
    expect(lane.dots, isEmpty, reason: 'tous arrivés');
    expect(lane.shown, lessThan(1000));
  });

  test('carte : appareils rangés en branches (infra, postes, Wi-Fi)', () {
    final internet = MapNode('Internet', NodeKind.site);
    final box = MapNode('livebox', NodeKind.gateway);
    internet.children.add(box);
    MapNode dev(String id, String role) => MapNode(id, NodeKind.device)..role = role;
    box.children.addAll([
      MapNode('SRV-PROXMOX01', NodeKind.machine),
      dev('nas.home', 'NAS'),
      dev('ilo.home', 'Carte de gestion (iLO)'),
      dev('imprimante', 'Imprimante'),
      dev('pc-bureau', 'Poste de travail'),
      for (var i = 0; i < 10; i++) dev('galaxy-$i', 'Téléphone / tablette'),
    ]);
    final topo = Topology.from(SiteStatus.fromJson(Demo.call('GET', '/api/status') as Map<String, dynamic>));
    final net = FlowNetwork.build(internet, topo, const FlowView(), width: 390);
    final groups = net.nodes.where((n) => n.node.kind == NodeKind.group).map((n) => n.node.label).toList();
    expect(groups, ['Serveurs et infra (3)', 'Postes et objets (2)', 'Wi-Fi (10)']);
    final wifi = net.nodes.firstWhere((n) => n.node.label.startsWith('Wi-Fi'));
    expect(wifi.children.every((c) => c.node.id.startsWith('galaxy')), isTrue);
    expect(net.size.width, lessThan(390 * 1.15), reason: 'tient (presque) en largeur');
    // Peu d'appareils, ou tous de la même sorte : pas de groupes.
    final small = MapNode('Internet', NodeKind.site)
      ..children.add(MapNode('box', NodeKind.gateway)..children.addAll([dev('a', 'NAS'), dev('b', 'Imprimante')]));
    expect(FlowNetwork.build(small, topo, const FlowView()).nodes.any((n) => n.node.kind == NodeKind.group), isFalse);
  });

  test('globe : le centre de l\'écran est le point regardé, zoom borné', () {
    final cam = GlobeCamera()
      ..lat = 48.1
      ..lon = -1.7;
    const size = Size(400, 400);
    final (la, lo) = cam.unproject(const Offset(200, 200), size)!;
    expect(la, closeTo(48.1, 0.01));
    expect(lo, closeTo(-1.7, 0.01));
    expect(cam.unproject(const Offset(5, 5), size), isNull, reason: 'hors du globe');
    // Un peu au-dessus du centre : plus au nord, même longitude.
    final (north, lon2) = cam.unproject(const Offset(200, 150), size)!;
    expect(north, greaterThan(48.1));
    expect(lon2, closeTo(-1.7, 0.5));
    cam
      ..zoomStart()
      ..zoomBy(10);
    expect(cam.zoom, 4);
    // Zoomé ×4 : le même écart à l'écran couvre 4 fois moins de terrain.
    final (n4, _) = cam.unproject(const Offset(200, 150), size)!;
    expect(n4 - 48.1, lessThan((north - 48.1) / 3));
  });

  test('téléphone : un switch se replie, son trafic et ses appareils passent par lui ; noms raccourcis', () {
    MapNode tree() {
      final internet = MapNode('Internet', NodeKind.site);
      final box = MapNode('box', NodeKind.gateway);
      final sw = MapNode('switch-bureau', NodeKind.network);
      internet.children.add(box);
      box.children.add(sw);
      for (var i = 0; i < 3; i++) {
        sw.children.add(MapNode('pc-$i.home', NodeKind.device)..ip = '192.168.1.${10 + i}');
      }
      return internet;
    }

    final topo = Topology.from(SiteStatus.fromJson(Demo.call('GET', '/api/status') as Map<String, dynamic>));
    const view = FlowView(pairs: [FlowPair('8.8.8.8', '192.168.1.11', 5e5, 1e3)]);
    final shown = FlowNetwork.build(tree(), topo, view, width: 390);
    expect(shown.nodes.where((n) => n.node.id.startsWith('pc-')).length, 3, reason: 'petit switch : déplié');
    final folded = FlowNetwork.build(tree(), topo, view, width: 390, open: {'switch-bureau'});
    final sw = folded.nodes.singleWhere((n) => n.node.id == 'switch-bureau');
    expect(sw.folded, isTrue, reason: 'replié à la main');
    expect(folded.nodes.where((n) => n.node.id.startsWith('pc-')), isEmpty);
    expect(sw.rx, 5e5, reason: 'le trafic du poste arrive au switch replié');
    expect(leafCount(sw.node), 3);
    expect(shortLabel('netgearwifi.home'), 'netgearwifi');
    expect(shortLabel('nas.lan'), 'nas');
    expect(shortLabel('srv.synkso.fr'), 'srv.synkso.fr', reason: 'un vrai domaine reste');
  });

  test('téléphone : les gros groupes sont repliés d\'office, tablette non', () {
    final internet = MapNode('Internet', NodeKind.site);
    final box = MapNode('livebox', NodeKind.gateway);
    internet.children.add(box);
    for (var i = 0; i < 5; i++) {
      box.children.add(MapNode('appareil-$i', NodeKind.device));
    }
    box.children.add(MapNode('serveur', NodeKind.machine)); // deux sortes : regroupés
    final topo = Topology.from(SiteStatus.fromJson(Demo.call('GET', '/api/status') as Map<String, dynamic>));
    devices(FlowNetwork n) => n.nodes.where((n) => n.node.id.startsWith('appareil')).length;
    expect(devices(FlowNetwork.build(internet, topo, const FlowView(), width: 390)), 0);
    expect(devices(FlowNetwork.build(internet, topo, const FlowView(), width: 900)), 5);
    expect(
      devices(FlowNetwork.build(internet, topo, const FlowView(), width: 390, open: {'livebox · Postes et objets'})),
      5,
      reason: 'déplié à la main',
    );
  });
}
