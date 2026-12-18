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

  test('vue logique : les hôtes seulement, VM et conteneurs imbriqués', () {
    final root = topo.logical();
    final ids = root.children.map((c) => c.id).toList();
    expect(ids, containsAll(['pve', 'NAS Synology']));
    for (final notHost in ['Box internet', 'Switch bureau', 'Borne Wi-Fi salon', 'Téléphone de Julie', 'Imprimante']) {
      expect(find(root, notHost), isNull, reason: '$notHost appartient à la vue physique');
    }
    final pve = find(root, 'pve')!;
    // l'agent srv-docker tourne dans la VM 100 : il est rangé sous elle, avec ses conteneurs
    final vm = find(pve, 'VM srv-docker (100)')!;
    expect(vm.machine?.host, 'srv-docker');
    expect(vm.ip, '192.168.1.20');
    expect(vm.children.map((c) => c.id), contains('nextcloud'));
    expect(root.children.where((c) => c.id == 'srv-docker'), isEmpty, reason: 'pas en double');
    // le Pi-hole scanné est le LXC 200 : fusionné, pas en double
    expect(find(pve, 'LXC pihole (200)')!.ip, '192.168.1.53');
    expect(find(root, 'Pi-hole'), isNull);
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

  test('VM Hyper-V rangées sous l\'hôte Windows qui les remonte', () {
    final j = Demo.call('GET', '/api/status') as Map<String, dynamic>;
    final results = [...(j['results'] as List<dynamic>)];
    final host = (results.firstWhere((r) => (r as Map)['check'] == 'proxmox') as Map)['labels']?['agent'];
    results.add({
      'check': 'hyperv',
      'target': 'VM SRV-AD',
      'status': 'ok',
      'message': 'En marche · CPU 3 %',
      'time': DateTime.now().toUtc().toIso8601String(),
      'labels': {'kind': 'vm', 'name': 'SRV-AD', 'mac': '00:15:5d:01:02:03', 'agent': ?host},
    });
    final topo = Topology.from(SiteStatus.fromJson({...j, 'results': results}));
    final vm = find(topo.logical(), 'VM SRV-AD')!;
    expect(vm.role, 'Machine virtuelle Hyper-V');
    expect(vm.kind, NodeKind.vm);
    expect(find(find(topo.logical(), 'pve')!, 'VM SRV-AD'), isNotNull);
  });
}
