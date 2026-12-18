import 'models.dart';
import 'i18n.dart';

/// Nature d'un élément de la carte (sert à choisir l'icône et le regroupement).
enum NodeKind { site, gateway, network, machine, vm, lxc, container, service, device, group }

/// Un élément de la carte du réseau.
class MapNode {
  final String id; // nom affiché, aussi utilisé pour les liens « branché sur »
  final NodeKind kind;
  String label;
  String role = '';
  String ip = '';
  String mac = '';
  String vendor = '';
  String virt = ''; // hyperviseur si l'agent tourne dans une VM
  Status status;
  bool muted = false;
  bool guessed = false; // lien physique supposé (pas renseigné)
  Status inherited = Status.ok; // pire état de ce qui tourne dessus mais n'est pas affiché (VM, conteneurs)
  Result? result; // mesure principale (appareil, VM…)
  Machine? machine; // agent Vigix installé dessus
  final List<MapNode> children = [];

  MapNode(this.id, this.kind, {String? label, this.status = Status.ok}) : label = label ?? id;

  /// Pire état de l'élément et de tout ce qu'il contient (éléments sans alerte exclus).
  Status get worst {
    var w = muted ? Status.ok : status;
    if (inherited.severity > w.severity) w = inherited;
    if (machine != null && machine!.worst.severity > w.severity) w = machine!.worst;
    for (final c in children) {
      if (c.worst.severity > w.severity) w = c.worst;
    }
    return w;
  }

  /// Nombre d'éléments contenus, récursivement.
  int get size => children.fold(0, (n, c) => n + 1 + c.size);

  /// Équipement physique : peut être « branché sur » un autre.
  bool get physical => switch (kind) {
    NodeKind.gateway || NodeKind.network || NodeKind.device => true,
    NodeKind.machine => virt.isEmpty,
    _ => false,
  };

  String get subtitle => [
    if (role.isNotEmpty) role,
    if (ip.isNotEmpty) ip,
    if (vendor.isNotEmpty) vendor,
    if (virt.isNotEmpty) 'VM $virt',
  ].join(' · ');
}

bool _isGateway(String role) => role.startsWith(tr('Passerelle')) || role.startsWith('Routeur');
bool _isNetwork(String role) => role.startsWith('Switch') || role.startsWith('Borne') || role.startsWith('Routeur');
bool _isWireless(String role) => role.startsWith('Téléphone') || role.startsWith('Tablette');

Set<String> _split(String? s) =>
    (s ?? '').split(',').map((e) => e.trim().toLowerCase()).where((e) => e.isNotEmpty).toSet();

/// Construit les deux vues de la carte à partir du dernier état du site.
class Topology {
  final String site;
  final List<MapNode> machines = []; // agents Vigix (le hub en premier)
  final List<MapNode> devices = []; // appareils du réseau (cibles) non rattachés
  final List<MapNode> guests = []; // VM et LXC Proxmox
  MapNode? gateway;

  Topology._(this.site);

  /// Adresse IP → nom de l'équipement physique qui la porte (une VM pointe vers
  /// son hyperviseur) : sert à placer les flux sur la carte physique.
  final Map<String, String> ipOwner = {};

  /// Adresse IP → nom le plus précis connu (machine, VM, appareil).
  final Map<String, String> ipName = {};

  factory Topology.from(SiteStatus s) {
    final t = Topology._(s.site.isEmpty ? 'Site' : s.site);
    final machineNodes = <String, MapNode>{};
    final machineMacs = <MapNode, Set<String>>{};
    final machineIps = <MapNode, Set<String>>{};

    for (final m in Machine.fromStatus(s)) {
      final n = MapNode(m.host, NodeKind.machine)..machine = m;
      final id = m.identity;
      if (id != null) {
        n.virt = id.labels['virtual'] ?? '';
        machineMacs[n] = _split(id.labels['macs']);
        machineIps[n] = _split(id.labels['ips']);
        n.ip = machineIps[n]!.isEmpty ? '' : machineIps[n]!.first;
      }
      n.role = m.isHub ? tr('Hub Vigix') : tr('Agent Vigix');
      for (final r in m.results.where((r) => r.check == 'docker')) {
        n.children.add(
          MapNode(r.shortTarget, NodeKind.container, status: r.status)
            ..result = r
            ..muted = r.muted
            ..role = r.labels['image'] ?? '',
        );
      }
      // Applications de l'hôte : paquets et sauvegardes Synology, services Windows surveillés.
      for (final r in m.results.where((r) => r.check == 'synology' || r.check == 'services')) {
        n.children.add(
          MapNode(r.shortTarget, NodeKind.service, status: r.status)
            ..result = r
            ..muted = r.muted
            ..role = switch (r.labels['kind']) {
              'sauvegarde' => 'Sauvegarde',
              'paquet' => r.labels['state'] == 'stopped' ? tr('Application (arrêtée)') : tr('Application'),
              _ => tr('Service Windows'),
            },
        );
      }
      machineNodes[m.host] = n;
      t.machines.add(n);
    }

    // VM et LXC Proxmox, VM Hyper-V : rangées sous la machine qui les remonte.
    final guestMacs = <MapNode, Set<String>>{};
    final guestOwner = <MapNode, MapNode>{};
    for (final r in s.results.where((r) => r.check == 'proxmox' || r.check == 'hyperv')) {
      final kind = r.labels['kind'];
      if (kind != 'qemu' && kind != 'lxc' && kind != 'vm') continue;
      final g = MapNode(r.shortTarget, kind == 'lxc' ? NodeKind.lxc : NodeKind.vm, status: r.status)
        ..result = r
        ..muted = r.muted
        ..role = kind == 'lxc'
            ? tr('Conteneur LXC')
            : r.check == 'hyperv'
            ? tr('Machine virtuelle Hyper-V')
            : tr('Machine virtuelle');
      guestMacs[g] = _split(r.labels['mac']);
      final owner = machineNodes[r.agentOr(s.host)];
      if (owner != null) guestOwner[g] = owner;
      t.guests.add(g);
    }

    // Un agent installé dans une VM se range sous elle (même adresse MAC).
    for (final g in t.guests) {
      final macs = guestMacs[g]!;
      if (macs.isEmpty) continue;
      for (final m in t.machines.toList()) {
        if (m != guestOwner[g] && machineMacs[m]?.intersection(macs).isNotEmpty == true) {
          g.machine = m.machine;
          g.ip = m.ip;
          g.children.addAll(m.children);
          t.machines.remove(m);
        }
      }
    }
    for (final g in t.guests) {
      final owner = guestOwner[g];
      if (owner != null) {
        owner.children.insert(0, g);
      }
    }
    // Adresses des machines ; celles d'un agent rangé dans une VM vont à l'hyperviseur.
    for (final e in machineIps.entries) {
      var host = e.key;
      for (final g in t.guests) {
        if (g.machine != null && g.machine == e.key.machine && guestOwner[g] != null) host = guestOwner[g]!;
      }
      for (final ip in e.value) {
        t.ipOwner[ip] = host.id;
        t.ipName[ip] = e.key.id;
      }
    }
    for (final g in t.guests) {
      if (g.ip.isNotEmpty && guestOwner[g] != null) t.ipOwner[g.ip] = guestOwner[g]!.id;
      if (g.ip.isNotEmpty) t.ipName.putIfAbsent(g.ip, () => g.label);
    }

    // Appareils du réseau : rattachés à un agent ou à une VM s'ils les désignent.
    for (final r in s.results.where((r) => r.check == 'cible')) {
      final d = MapNode(r.shortTarget, NodeKind.device, status: r.status)
        ..result = r
        ..muted = r.muted
        ..role = r.labels['role'] ?? ''
        ..ip = r.labels['address'] ?? ''
        ..mac = (r.labels['mac'] ?? '').toLowerCase()
        ..vendor = r.labels['vendor'] ?? '';
      MapNode? same;
      for (final m in t.machines) {
        if ((d.ip.isNotEmpty && machineIps[m]?.contains(d.ip) == true) ||
            (d.mac.isNotEmpty && machineMacs[m]?.contains(d.mac) == true)) {
          same = m;
        }
      }
      for (final g in t.guests) {
        if (d.mac.isNotEmpty && guestMacs[g]!.contains(d.mac)) same = g;
      }
      if (same != null) {
        if (d.ip.isNotEmpty) {
          t.ipOwner.putIfAbsent(d.ip, () => guestOwner[same]?.id ?? same!.id);
          t.ipName.putIfAbsent(d.ip, () => same!.label);
        }
        if (same.ip.isEmpty) same.ip = d.ip;
        if (same.vendor.isEmpty) same.vendor = d.vendor;
        continue;
      }
      if (d.ip.isNotEmpty) {
        t.ipOwner[d.ip] = d.id;
        t.ipName[d.ip] = d.label;
      }
      if (t.gateway == null && _isGateway(d.role)) {
        t.gateway = MapNode(d.id, NodeKind.gateway, status: d.status)
          ..result = r
          ..muted = d.muted
          ..role = d.role
          ..ip = d.ip
          ..mac = d.mac
          ..vendor = d.vendor;
        continue;
      }
      t.devices.add(_isNetwork(d.role) ? _retype(d, NodeKind.network) : d);
    }
    return t;
  }

  static MapNode _retype(MapNode d, NodeKind k) => MapNode(d.id, k, status: d.status)
    ..result = d.result
    ..muted = d.muted
    ..role = d.role
    ..ip = d.ip
    ..mac = d.mac
    ..vendor = d.vendor;

  /// Vue logique : qui fait quoi sur le réseau (agents, VM, conteneurs, appareils par type).
  /// Vue logique : les hôtes seulement (machines avec agent, NAS, serveurs),
  /// chacun avec ses VM, LXC et conteneurs. Le réseau est dans la vue physique.
  MapNode logical() {
    final root = MapNode(site, NodeKind.site);
    root.children.addAll(machines);
    root.children.addAll(devices.where((d) => d.kind == NodeKind.device && _isHostDevice(d.role)));
    return root;
  }

  static bool _isHostDevice(String role) =>
      const ['NAS', 'Serveur', 'Contrôleur', 'Proxmox', 'Hyper-V', 'Hyperviseur', 'Partage SMB'].any(role.startsWith);

  /// Équipements physiques, candidats pour « branché sur ».
  List<MapNode> get equipment => [?gateway, ...devices, ...machines.where((m) => m.physical)];

  /// Vue physique : quel équipement est branché sur quel autre.
  /// Les switchs ne le disent pas : liens renseignés dans l'appli (uplinks),
  /// sinon tout est rattaché à la box. Les téléphones vont sur la borne Wi-Fi
  /// quand il n'y en a qu'une (lien « supposé »).
  MapNode physical(Map<String, String> uplinks) {
    final root = MapNode('Internet', NodeKind.site);
    final items = <String, MapNode>{};
    for (final e in equipment) {
      // copies : un élément n'apparaît qu'une fois et sans ses VM/conteneurs
      // état : celui de l'équipement et de tout ce qui tourne dessus (VM, conteneurs)
      final c = MapNode(e.id, e.kind, status: e.status)
        ..inherited = e.worst
        ..result = e.result
        ..muted = e.muted
        ..role = e.role
        ..ip = e.ip
        ..mac = e.mac
        ..vendor = e.vendor
        ..machine = e.machine;
      final vms = e.children.where((x) => x.kind == NodeKind.vm || x.kind == NodeKind.lxc).length;
      final cts = _count(e, NodeKind.container);
      if (vms + cts > 0) {
        c.role = [
          if (c.role.isNotEmpty) c.role,
          if (vms > 0) '$vms VM/LXC',
          if (cts > 0) '$cts conteneur(s)',
        ].join(' · ');
      }
      items[e.id] = c;
    }
    final lan = gateway != null ? items[gateway!.id]! : MapNode(tr('Box / routeur (non détecté)'), NodeKind.group);
    root.children.add(lan);
    final aps = items.values.where((n) => n.role.startsWith('Borne')).toList();

    for (final n in items.values) {
      if (n == lan) continue;
      var parent = items[uplinks[n.id]];
      if (parent != null && _createsCycle(n, parent, items, uplinks)) parent = null;
      if (parent == null && aps.length == 1 && _isWireless(n.role)) {
        parent = aps.first;
        n.guessed = true;
      }
      (parent ?? lan).children.add(n);
    }
    _sort(root);
    return root;
  }

  static int _count(MapNode n, NodeKind k) => n.children.fold(0, (s, c) => s + (c.kind == k ? 1 : 0) + _count(c, k));

  static bool _createsCycle(MapNode n, MapNode parent, Map<String, MapNode> items, Map<String, String> uplinks) {
    var cur = parent.id;
    for (var i = 0; i < items.length; i++) {
      if (cur == n.id) return true;
      final next = uplinks[cur];
      if (next == null || !items.containsKey(next)) return false;
      cur = next;
    }
    return true;
  }

  /// Équipements réseau d'abord, puis machines, puis appareils.
  static void _sort(MapNode n) {
    int rank(MapNode x) => switch (x.kind) {
      NodeKind.network => 0,
      NodeKind.machine => 1,
      _ => 2,
    };
    n.children.sort((a, b) => rank(a) != rank(b) ? rank(a) - rank(b) : a.label.compareTo(b.label));
    n.children.forEach(_sort);
  }
}
