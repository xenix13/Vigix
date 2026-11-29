import 'package:flutter_test/flutter_test.dart';
import 'package:vigix/demo.dart';
import 'package:vigix/models.dart';
import 'package:vigix/topology.dart';

MapNode? find(MapNode n, String id) {
  if (n.id == id) return n;
  for (final c in n.children) {
    final f = find(c, id);
    if (f != null) return f;
  }
  return null;
}

void main() {
  final status = SiteStatus.fromJson(Demo.call('GET', '/api/status') as Map<String, dynamic>);
  final topo = Topology.from(status);

  test('vue logique : box, agents, VM imbriquées, appareils groupés', () {
    final root = topo.logical();
    final box = root.children.single;
    expect(box.id, 'Box internet');
    expect(box.kind, NodeKind.gateway);
    final pve = find(root, 'pve')!;
    expect(pve.kind, NodeKind.machine);
    // l'agent srv-docker tourne dans la VM 100 : il est rangé sous elle, avec ses conteneurs
    final vm = find(pve, 'VM srv-docker (100)')!;
    expect(vm.machine?.host, 'srv-docker');
    expect(vm.ip, '192.168.1.20');
    expect(vm.children.map((c) => c.id), contains('nextcloud'));
    expect(find(box, 'srv-docker'), isNull, reason: 'pas en double à la racine');
    // le Pi-hole scanné est le LXC 200 : fusionné, pas en double
    expect(find(pve, 'LXC pihole (200)')!.ip, '192.168.1.53');
    expect(find(root, 'Pi-hole'), isNull);
    expect(find(root, 'Serveurs et services')!.children.map((c) => c.id), contains('NAS Synology'));
    expect(find(box, 'Switch bureau')!.kind, NodeKind.network);
    expect(root.worst, Status.critical);
  });

  test('vue physique : liens renseignés, supposés, VM exclues', () {
    final root = topo.physical({'NAS Synology': 'Switch bureau', 'Poste de Marc': 'Switch bureau'});
    final box = root.children.single;
    final sw = find(box, 'Switch bureau')!;
    expect(sw.children.map((c) => c.id), containsAll(['NAS Synology', 'Poste de Marc']));
    final phone = find(find(box, 'Borne Wi-Fi salon')!, 'Téléphone de Julie')!;
    expect(phone.guessed, isTrue);
    expect(find(root, 'VM srv-docker (100)'), isNull);
    expect(find(root, 'srv-docker'), isNull, reason: 'machine virtuelle');
    expect(find(box, 'pve')!.role, contains('VM/LXC'));
    expect(find(box, 'pve')!.worst, Status.critical, reason: 'nextcloud en panne dans une VM de pve');
  });

  test('vue physique : un lien en boucle est ignoré', () {
    final root = topo.physical({'Switch bureau': 'Borne Wi-Fi salon', 'Borne Wi-Fi salon': 'Switch bureau'});
    expect(find(root, 'Switch bureau'), isNotNull);
    expect(find(root, 'Borne Wi-Fi salon'), isNotNull);
  });
}
