import 'demo_flows.dart';
import 'demo_logs.dart';
import 'demo_protect.dart';

import 'dart:math' as math;

import 'i18n.dart';

/// Données de démonstration : pour découvrir l'appli sans agent installé.
class Demo {
  static final _pending = <String>{'7c1e9a20b4d35f88'};
  static final _accepted = <String>{};
  static final _muted = <String>{'cible|Téléphone de Julie', 'cible|Poste de Marc'};
  static bool _switched = false;
  static bool _updated = false;

  static Map<String, dynamic> _update() {
    final v = _updated ? '0.14.0' : '0.13.2';
    return {
      'current': v,
      'latest': '0.14.0',
      'available': !_updated,
      'can_update': true,
      'agents': [
        {'host': 'pve', 'version': v, 'online': true, 'self': true},
        {'host': 'srv-docker', 'version': v, 'online': true},
        {'host': 'srv-ad', 'version': v, 'online': true},
      ],
      'update': {
        'running': false,
        if (_updated) 'target': '0.14.0',
        if (_updated)
          'steps': [
            {'host': 'srv-ad', 'from': '0.13.2', 'state': 'done'},
            {'host': 'srv-docker', 'from': '0.13.2', 'state': 'done'},
            {'host': 'pve', 'from': '0.13.2', 'state': 'done'},
          ],
      },
    };
  }

  static Map<String, dynamic> _stack() {
    Map<String, dynamic> m(String id, String host, String role, int prio, String ip) => {
      'id': id,
      'host': host,
      'url': 'https://$ip:9100',
      'fingerprint': '',
      'role': role,
      'priority': prio,
      'self': role == 'master',
    };
    return {
      'master': _switched ? 'b' : 'a',
      'self': _switched ? 'b' : 'a',
      'preempt': true,
      'editable': !_switched,
      'members': [
        m('a', 'pve', _switched ? 'standby' : 'master', 200, '192.168.1.10'),
        m('b', 'srv-docker', _switched ? 'master' : 'standby', 100, '192.168.1.20'),
        m('c', 'srv-ad', 'standby', 100, '192.168.1.21'),
      ],
    };
  }

  static final _uplinks = <String, String>{'NAS Synology': 'Switch bureau', 'Poste de Marc': 'Switch bureau'};

  static Map<String, dynamic>? _forward; // réglage d'envoi des journaux de la démo

  static String? _language;

  static dynamic call(String method, String path, [Map<String, dynamic>? body]) {
    if (path == '/api/alerts' && body != null) {
      final key = '${body['check']}|${body['target']}';
      body['alert'] == true ? _muted.remove(key) : _muted.add(key);
      return {'alert': body['alert']};
    }
    if (path == '/api/status') return _status();
    if (path == '/api/map') {
      return {
        'uplinks': Map.of(_uplinks),
        'auto': {
          'Imprimante': {'parent': 'Switch bureau', 'port': 'port 5'},
        },
      };
    }
    if (path.split('?').first == '/api/snmp') return _snmp();
    if (path == '/api/backups') return _backups();
    if (path.split('?').first == '/api/events') return _events();
    if (path == '/api/reports') return _reportsList();
    if (path.startsWith('/api/reports/') && path.endsWith('/send')) {
      return {'sent': DateTime.now().toUtc().toIso8601String()};
    }
    if (path.startsWith('/api/reports/')) return _report(path.substring('/api/reports/'.length));
    if (path == '/api/diagnostic') {
      final since = DateTime.now().subtract(const Duration(minutes: 7));
      String two(int n) => n.toString().padLeft(2, '0');
      final t = '${two(since.hour)} h ${two(since.minute)}';
      return {
        'incidents': [
          {
            'target': 'NAS Synology',
            'since': since.toUtc().toIso8601String(),
            'impact': 0,
            'text': tr(
              'NAS Synology ne répond plus depuis {0} ; dernier journal à {1} : « Volume 1 : le système de fichiers est passé en lecture seule ».',
              [t, t],
            ),
          },
        ],
      };
    }
    if (Uri.parse(path).path == '/api/language') {
      if (body != null) _language = body['language'] as String;
      return {
        'language': _language ?? appLang.value,
        'languages': ['fr', 'en'],
        'agents': [
          {'host': 'srv-docker', 'language': _language ?? appLang.value},
          {'host': 'srv-ad', 'language': _language ?? appLang.value},
        ],
      };
    }
    if (path == '/api/stack') return _stack();
    if (path.split('?').first == '/api/update') {
      if (method == 'POST') _updated = true;
      return _update();
    }
    if (path == '/api/stack/switchover') {
      _switched = !_switched;
      return {'ok': true};
    }
    if (path == '/api/map/uplink' && body != null) {
      final parent = body['parent'] as String? ?? '';
      parent.isEmpty ? _uplinks.remove(body['node']) : _uplinks[body['node'] as String] = parent;
      return body;
    }
    if (path == '/api/flows') return DemoFlows.view();
    if (path == '/api/geo/home' && body != null) {
      DemoGeo.home = body['auto'] == true ? null : {'lat': body['lat'], 'lon': body['lon'], 'city': body['city']};
      return {'ok': true};
    }
    if (path == '/api/geo') return DemoGeo.view();
    if (path == '/api/protect') return DemoProtect.view();
    if (path == '/api/protect/approve' && body != null) return DemoProtect.approve(body['mac'] as String);
    if (path == '/api/logs/forward') {
      if (method == 'PUT' && body != null) {
        _forward = body['disabled'] == true ? null : body;
      }
      final on = _forward != null;
      return {
        if (on) 'config': _forward,
        'sent': on ? 1284 : 0,
        'dropped': 0,
        if (on) 'last_ok': DateTime.now().subtract(const Duration(seconds: 4)).millisecondsSinceEpoch,
        'agents': [
          {
            'host': 'nas',
            'status': {if (on) 'config': _forward, 'sent': on ? 312 : 0, 'dropped': 0},
          },
        ],
      };
    }
    if (path == '/api/logs/categories') {
      if (method == 'PUT') {
        DemoLogs.rules = [for (final r in (body as Map)['rules'] as List) (r as Map).cast<String, dynamic>()];
      }
      return {'categories': DemoLogs.categories, 'rules': DemoLogs.rules};
    }
    if (path.startsWith('/api/logs/patterns')) {
      final q = Uri.parse(path).queryParameters;
      return q['all'] == '1' ? DemoLogs.summary(q) : DemoLogs.patterns(q);
    }
    if (path.startsWith('/api/logs')) return DemoLogs.search(Uri.parse(path).queryParameters);
    if (path.startsWith('/api/history')) return _history(Uri.parse(path).queryParameters);
    if (path == '/api/agents') return _agents();
    final accept = RegExp(r'^/api/agents/([^/]+)/accept$').firstMatch(path);
    if (accept != null) {
      if (_pending.remove(accept.group(1))) _accepted.add(accept.group(1)!);
      return null;
    }
    if (method == 'DELETE') {
      _pending.remove(path.split('/').last);
      _accepted.remove(path.split('/').last);
      return null;
    }
    return null;
  }

  static Map<String, dynamic> _r(
    String check,
    String target,
    String status,
    String msg, [
    String? agent,
    Map<String, String> labels = const {},
  ]) => {
    if (RegExp(r'(\d+(?:\.\d+)?) (%|ms|°C)').firstMatch(msg) case final m?) ...{
      'value': double.parse(m.group(1)!),
      'unit': m.group(2)!,
    },
    'check': check,
    'target': agent == null ? target : '[$agent] $target',
    'status': status,
    'message': msg,
    'labels': {'agent': ?agent, ...labels},
  };

  static Map<String, dynamic> _host(String? agent, String ip, String mac, [String virt = '']) => _r(
    'host',
    'machine',
    'ok',
    virt.isEmpty ? tr('Machine physique') : tr('Machine virtuelle ({0})', [virt]),
    agent,
    {'ips': ip, 'macs': mac, 'os': 'linux', if (virt.isNotEmpty) 'virtual': virt},
  );

  static Map<String, dynamic> _dev(
    String name,
    String status,
    String msg,
    String role,
    String ip,
    String mac,
    String vendor,
  ) => _r('cible', name, status, msg, null, {'role': role, 'address': ip, 'mac': mac, 'vendor': vendor});

  static Map<String, dynamic> _status() => _applyMuted({
    'site': 'Maison (démo)',
    'public_ip': '203.0.113.42',
    'host': 'pve',
    'collected_at': DateTime.now().toUtc().toIso8601String(),
    'results': [
      ...DemoProtect.results(),
      _r('resources', 'cpu', 'ok', tr('CPU à 12 %')),
      _r('resources', 'ram', 'ok', tr('RAM utilisée à 61 %')),
      _r('resources', 'disque /', 'ok', tr('Disque / rempli à 42 %')),
      _r(
        'journaux',
        'Échecs de connexion répétés',
        'warning',
        tr(
          '14 lignes en 5 min sur srv-ad · dernière : Échec d\'ouverture de session pour « administrateur » depuis 192.168.1.77',
        ),
        null,
        {'hosts': 'srv-ad', 'query': ''},
      ),
      _r('journaux', 'Message critique', 'ok', tr('Rien à signaler (15 min)')),
      _r('journaux', 'Sauvegarde échouée', 'ok', tr('Rien à signaler (1 h)')),
      _r('proxmox', 'nœud pve', 'ok', tr('En ligne depuis 23 j · CPU 9 % · RAM 58 %')),
      _host(null, '192.168.1.10', '3c:a8:2a:10:00:01'),
      _r('proxmox', 'VM srv-docker (100)', 'ok', tr('En marche · CPU 4 % · RAM 47 %'), null, {
        'kind': 'qemu',
        'node': 'pve',
        'mac': 'bc:24:11:00:01:00',
      }),
      _r('proxmox', 'VM win-ad (101)', 'ok', tr('En marche · CPU 2 % · RAM 71 %'), null, {
        'kind': 'qemu',
        'node': 'pve',
        'mac': 'bc:24:11:00:01:01',
      }),
      _r('proxmox', 'LXC pihole (200)', 'ok', tr('En marche · CPU 1 % · RAM 22 % · verrou : backup'), null, {
        'kind': 'lxc',
        'node': 'pve',
        'mac': 'bc:24:11:00:02:00',
      }),
      _r('proxmox', 'stockage local-lvm (pve)', 'warning', tr('Rempli à 88 % (412.0 Go / 468.0 Go)')),
      _r('smart', 'WDC WD40EFRX (/dev/sda)', 'ok', tr('Disque en bonne santé · 34 °C')),
      _r('smart', 'Samsung 980 (/dev/nvme0)', 'ok', tr('Disque en bonne santé · 41 °C · usure 7 %')),
      _r('mises à jour', 'hôte pve', 'warning', tr('14 mise(s) à jour dont 3 de sécurité')),
      _r(
        'vigix',
        'processeur',
        'ok',
        tr(
          "0,9 % d'un cœur (agent 0,4 %, commandes 0,5 %) · ping 0,4 %, smartctl 0,1 % · moyenne depuis le démarrage 1,1 %",
        ),
      ),
      _r('vigix', 'mémoire', 'ok', tr("46 Mo utilisés par l'agent")),
      _dev(
        'Box internet',
        'ok',
        tr('Joignable (1.2 ms)'),
        'Passerelle / box',
        '192.168.1.1',
        '00:24:d4:aa:00:01',
        'Freebox',
      ),
      _r('cible', 'Switch bureau', 'ok', tr('Joignable (1.9 ms)'), null, {
        'role': 'Switch',
        'address': '192.168.1.3',
        'mac': '28:80:88:00:00:03',
        'vendor': 'Netgear',
        'snmp': 'on',
      }),
      _r('snmp', 'Switch bureau', 'ok', tr('6/8 ports actifs · ↓ 84 Mb/s ↑ 12 Mb/s · en marche depuis 41 j'), null, {
        'kind': 'snmp',
        'address': '192.168.1.3',
      }),
      _dev(
        'Borne Wi-Fi salon',
        'ok',
        tr('Joignable (2.8 ms)'),
        'Borne Wi-Fi',
        '192.168.1.4',
        '28:80:88:00:00:04',
        'Netgear',
      ),
      _dev(
        'NAS Synology',
        'critical',
        tr('Injoignable (port 445, https://192.168.1.40:5001 (pas de réponse))'),
        'NAS',
        '192.168.1.40',
        '00:11:32:00:00:40',
        'Synology',
      ),
      _dev(
        'iLO serveur',
        'ok',
        tr('Joignable (0.9 ms)'),
        'Carte de gestion (iLO / iDRAC / IPMI)',
        '192.168.1.11',
        '94:40:c9:00:00:11',
        'HPE',
      ),
      _dev('Pi-hole', 'ok', tr('Joignable (0.5 ms)'), 'Serveur DNS', '192.168.1.53', 'bc:24:11:00:02:00', ''),
      _dev('Imprimante', 'ok', tr('Joignable (6.1 ms)'), 'Imprimante', '192.168.1.60', '00:1b:a9:00:00:60', 'Brother'),
      _dev(
        'Poste de Marc',
        'ok',
        tr('Joignable (1.1 ms)'),
        'Poste de travail',
        '192.168.1.70',
        '00:d8:61:00:00:70',
        'Micro-Star',
      ),
      _dev(
        'Téléphone de Julie',
        'critical',
        tr('Injoignable (ping)'),
        'Téléphone / tablette',
        '192.168.1.81',
        '',
        'Apple',
      ),
      _host('srv-docker', '192.168.1.20', 'bc:24:11:00:01:00', 'KVM'),
      _r('resources', 'cpu', 'ok', tr('CPU à 3 %'), 'srv-docker'),
      _r('resources', 'ram', 'ok', tr('RAM utilisée à 44 %'), 'srv-docker'),
      _r('docker', 'plex', 'ok', tr('En marche (Up 6 days (healthy))'), 'srv-docker'),
      _r('docker', 'homeassistant', 'ok', tr('En marche (Up 6 days)'), 'srv-docker'),
      _r('docker', 'nextcloud', 'critical', tr('Redémarre en boucle (Restarting (1) 12 seconds ago)'), 'srv-docker'),
      _r('agent', 'agent srv-docker', 'ok', tr('Agent joignable (5 mesures)'), 'srv-docker'),
      _host('srv-ad', '192.168.1.21', 'bc:24:11:00:01:01', 'KVM'),
      _r('resources', 'cpu', 'ok', tr('CPU à 18 %'), 'srv-ad'),
      _r('resources', 'ram', 'ok', tr('RAM utilisée à 71 %'), 'srv-ad'),
      _r('services', 'services Windows', 'ok', tr('112 / 112 services automatiques en marche'), 'srv-ad'),
      _r('mises à jour', 'hôte srv-ad', 'ok', tr('Système à jour'), 'srv-ad'),
      _r('agent', 'agent srv-ad', 'ok', tr('Agent joignable (3 mesures)'), 'srv-ad'),
    ],
  });

  /// Courbes plausibles et stables (pas de hasard : mêmes données à chaque appel).
  static Map<String, dynamic> _applyMuted(Map<String, dynamic> st) {
    for (final r in st['results'] as List) {
      final m = r as Map<String, dynamic>;
      if (_muted.contains('${m['check']}|${m['target']}')) {
        m['labels'] = <String, dynamic>{...?(m['labels'] as Map<String, dynamic>?), 'no_alert': 'true'};
      }
    }
    return st;
  }

  static List<Map<String, dynamic>> _history(Map<String, String> q) {
    final hours = int.tryParse(q['hours'] ?? '1') ?? 1;
    final agent = q['agent'];
    final now = DateTime.now().toUtc().millisecondsSinceEpoch ~/ 60000 * 60;
    final n = (hours * 60).clamp(2, 180);
    final step = hours * 3600 ~/ n;
    List<Map<String, num>> curve(double base, double amp, double period, double phase, [double spike = 0]) => [
      for (var i = 0; i < n; i++)
        () {
          final t = now - (n - 1 - i) * step;
          var v = base + amp * math.sin(t / period + phase) + amp * 0.35 * math.sin(t / (period / 3.7) + phase * 2);
          if (spike > 0 && i > n * 0.62 && i < n * 0.7) v += spike;
          return {'t': t, 'v': double.parse(v.clamp(0, 100).toStringAsFixed(1))};
        }(),
    ];
    final all = <Map<String, dynamic>>[
      {'check': 'resources', 'target': 'cpu', 'unit': '%', 'points': curve(14, 6, 900, 0.3, 38)},
      {'check': 'resources', 'target': 'ram', 'unit': '%', 'points': curve(61, 3, 2400, 1.1)},
      {'check': 'resources', 'target': 'disque /', 'unit': '%', 'points': curve(42, 0.4, 9000, 0.2)},
      {'check': 'vigix', 'target': 'processeur', 'unit': '%', 'points': curve(1, 0.4, 900, 0.05)},
      {'check': 'vigix', 'target': 'mémoire', 'unit': 'Mo', 'points': curve(46, 2, 3000, 0.5)},
      {'check': 'smart', 'target': 'WDC WD40EFRX (/dev/sda)', 'unit': '°C', 'points': curve(34, 1.5, 3000, 0.7)},
      {'check': 'cible', 'target': 'Box internet', 'unit': 'ms', 'points': curve(1.4, 0.4, 600, 0.1)},
      {'check': 'cible', 'target': 'Borne Wi-Fi salon', 'unit': 'ms', 'points': curve(2.9, 0.9, 500, 1.9)},
      {'check': 'cible', 'target': 'Imprimante', 'unit': 'ms', 'points': curve(6, 2, 700, 2.4)},
      {
        'check': 'resources',
        'target': '[srv-docker] cpu',
        'agent': 'srv-docker',
        'unit': '%',
        'points': curve(22, 12, 700, 2.0),
      },
      {
        'check': 'resources',
        'target': '[srv-docker] ram',
        'agent': 'srv-docker',
        'unit': '%',
        'points': curve(44, 4, 1800, 0.5),
      },
      {
        'check': 'resources',
        'target': '[srv-ad] cpu',
        'agent': 'srv-ad',
        'unit': '%',
        'points': curve(17, 5, 1200, 1.4),
      },
      {
        'check': 'resources',
        'target': '[srv-ad] ram',
        'agent': 'srv-ad',
        'unit': '%',
        'points': curve(71, 2, 2600, 0.9),
      },
    ];
    return all.where((s) {
      final a = s['agent'] as String? ?? '';
      return agent == null || (agent == '-' ? a.isEmpty : a == agent);
    }).toList();
  }

  static List<Map<String, dynamic>> _agents() => [
    {
      'id': 'a1b2c3d4e5f60718',
      'host': 'srv-docker',
      'url': 'https://192.168.1.20:9100',
      'accepted': true,
      'last_seen': DateTime.now().toUtc().toIso8601String(),
    },
    {
      'id': '0f9e8d7c6b5a4932',
      'host': 'srv-ad',
      'url': 'https://192.168.1.30:9100',
      'accepted': true,
      'last_seen': DateTime.now().toUtc().toIso8601String(),
    },
    for (final id in {..._pending, ..._accepted})
      {'id': id, 'host': 'srv-rds', 'url': 'https://192.168.1.31:9100', 'accepted': _accepted.contains(id)},
  ];
}

/// Démo : sauvegardes Proxmox et Hyper Backup avec 90 jours d'historique.
Map<String, dynamic> _backups() {
  final now = DateTime.now();
  String day(int ago) {
    final d = now.subtract(Duration(days: ago));
    return '${d.year}-${d.month.toString().padLeft(2, '0')}-${d.day.toString().padLeft(2, '0')}';
  }

  List<Map<String, dynamic>> history(int size, {Set<int> warn = const {}, Set<int> crit = const {}}) => [
    for (var i = 89; i >= 0; i--)
      {
        'date': day(i),
        'status': crit.contains(i) ? 'critical' : (warn.contains(i) ? 'warning' : 'ok'),
        'age_h': crit.contains(i) ? 50.0 : 8.0,
        'points': 14,
        'size': size,
      },
  ];
  String at(Duration ago) => now.subtract(ago).toUtc().toIso8601String();
  return {
    'agents': [
      {
        'host': 'pve',
        'items': [
          {
            'target': 'VM srv-fichiers (101)',
            'source': 'Proxmox · nas-backup',
            'status': 'warning',
            'message': tr('Dernier point il y a 8 h · 14 point(s) · taille anormalement faible'),
            'last': at(const Duration(hours: 8)),
            'oldest': at(const Duration(days: 14)),
            'age_h': 8.0,
            'points': 14,
            'size': 2100000000,
            'median_size': 48000000000,
            'failures': 0,
            'anomalies': [tr('taille anormalement faible (2,1 Go, habituellement 48,0 Go)')],
            'history': history(48000000000, warn: {0}),
          },
          {
            'target': 'VM srv-ad (100)',
            'source': 'Proxmox · nas-backup',
            'status': 'ok',
            'message': tr('Dernier point il y a 8 h · 14 point(s)'),
            'last': at(const Duration(hours: 8)),
            'oldest': at(const Duration(days: 14)),
            'age_h': 8.0,
            'points': 14,
            'size': 31000000000,
            'median_size': 30800000000,
            'failures': 0,
            'history': history(31000000000, crit: {23, 24}),
          },
          {
            'target': 'LXC pihole (200)',
            'source': 'Proxmox · nas-backup',
            'status': 'ok',
            'message': tr('Dernier point il y a 8 h · 14 point(s)'),
            'last': at(const Duration(hours: 8)),
            'oldest': at(const Duration(days: 14)),
            'age_h': 8.0,
            'points': 14,
            'size': 410000000,
            'failures': 0,
            'history': history(410000000),
          },
        ],
      },
      {
        'host': 'nas',
        'items': [
          {
            'target': 'Sauvegarde « NAS vers OVH »',
            'source': 'Hyper Backup',
            'status': 'critical',
            'message': tr('Dernier point il y a 4 jours · dernier point valide trop ancien'),
            'last': at(const Duration(days: 4)),
            'oldest': at(const Duration(days: 60)),
            'age_h': 96.0,
            'points': 56,
            'duration_s': 1500.0,
            'median_duration_s': 1400.0,
            'failures': 3,
            'anomalies': [
              tr('dernier point valide trop ancien (4 jours)'),
              tr('3 échec(s) depuis le dernier point valide'),
            ],
            'history': history(0, warn: {3}, crit: {0, 1, 2}),
          },
        ],
      },
    ],
  };
}

const _monthNames = [
  'janvier',
  'février',
  'mars',
  'avril',
  'mai',
  'juin',
  'juillet',
  'août',
  'septembre',
  'octobre',
  'novembre',
  'décembre',
];

String _monthKey(DateTime d) => '${d.year}-${d.month.toString().padLeft(2, '0')}';
String _monthTitle(DateTime d) {
  final n = _monthNames[d.month - 1];
  return '${n[0].toUpperCase()}${n.substring(1)} ${d.year}';
}

Map<String, dynamic> _reportsList() {
  final now = DateTime.now();
  final prev = DateTime(now.year, now.month - 1);
  return {
    'email': true,
    'months': [
      {'month': _monthKey(now), 'title': _monthTitle(now), 'current': true},
      {
        'month': _monthKey(prev),
        'title': _monthTitle(prev),
        'current': false,
        'sent': DateTime(now.year, now.month, 1, 0, 5).toUtc().toIso8601String(),
      },
    ],
  };
}

Map<String, dynamic> _report(String month) {
  final now = DateTime.now();
  final current = month == _monthKey(now);
  final parts = month.split('-');
  final d = DateTime(int.parse(parts[0]), int.parse(parts[1]));
  final start = DateTime(d.year, d.month, 12, 14, 2);
  return {
    'month': month,
    'title': _monthTitle(d),
    'site': 'Maison (démo)',
    'current': current,
    'availability': current ? 99.81 : 99.62,
    'down_total': current ? '1 h 05' : '3 h 12',
    'devices': [
      {'target': 'NAS Synology', 'kind': 'appareil', 'percent': 98.7, 'down': '2 h 40'},
      {'target': 'Switch bureau', 'kind': 'appareil', 'percent': 99.95, 'down': '21 min'},
      {'target': 'agent pve', 'kind': 'agent', 'percent': 100, 'down': '0 min'},
    ],
    'incidents': [
      {
        'target': 'NAS Synology',
        'start': start.toUtc().toIso8601String(),
        'duration': '2 h 40',
        'ongoing': false,
        'text': tr(
          'NAS Synology ne répond plus depuis 14 h 02 ; cause probable : Switch bureau, dont il dépend, est tombé à 14 h 01 ; 6 appareils derrière Switch bureau sont touchés.',
        ),
      },
    ],
    'backups': [
      {
        'target': 'Sauvegarde « NAS vers OVH »',
        'status': 'critical',
        'ok_days': 26,
        'bad_days': 4,
        'info': tr('Dernier point il y a 4 jours'),
      },
      {
        'target': 'VM srv-ad (100)',
        'status': 'ok',
        'ok_days': 30,
        'bad_days': 0,
        'info': tr('Dernier point il y a 8 h'),
      },
    ],
    'backups_ok': 1,
    'new_devices': [
      {
        'name': 'aa:bb',
        'info': tr('Jamais vu avant : 192.168.1.50, Apple, arrivé à 09:12.'),
        'first': start.toUtc().toIso8601String(),
      },
    ],
    'updates': [
      {'host': 'srv-web', 'message': tr('14 mises à jour, dont 3 de sécurité')},
    ],
  };
}

/// Démo : historique des incidents.
Map<String, dynamic> _events() {
  final now = DateTime.now();
  String at(Duration ago) => now.subtract(ago).toUtc().toIso8601String();
  Map<String, dynamic> ev(String check, String target, String status, String msg, Duration start, Duration? end) => {
    'check': check,
    'target': target,
    'status': status,
    'message': msg,
    'start': at(start),
    if (end != null) 'end': at(end),
  };
  return {
    'events': [
      ev('cible', 'NAS Synology', 'critical', tr('Ne répond plus au ping'), const Duration(minutes: 7), null),
      ev(
        'agent',
        'agent srv-web',
        'critical',
        tr('Agent injoignable depuis le hub'),
        const Duration(hours: 5, minutes: 12),
        const Duration(hours: 4, minutes: 39),
      ),
      ev(
        'ressources',
        'srv-web disque /',
        'warning',
        tr('Disque / utilisé à 91 %'),
        const Duration(days: 1, hours: 3),
        const Duration(days: 1, hours: 1),
      ),
      ev(
        'cible',
        'Borne Wi-Fi étage',
        'critical',
        tr('Ne répond plus au ping'),
        const Duration(days: 3, hours: 2),
        const Duration(days: 3, hours: 1, minutes: 50),
      ),
    ],
  };
}

/// Démo : ports du switch du bureau, lus en SNMP.
Map<String, dynamic> _snmp() {
  Map<String, dynamic> port(
    int i, {
    bool up = true,
    double inM = 0,
    double outM = 0,
    List<String> devices = const [],
    int macs = 0,
    int errors = 0,
    int speed = 1000,
  }) => {
    'index': i,
    'name': 'port $i',
    'up': up,
    'admin': true,
    'speed_mbps': up ? speed : 0,
    'in_bps': inM * 1e6,
    'out_bps': outM * 1e6,
    'errors': errors,
    'macs': [for (var k = 0; k < (macs > 0 ? macs : devices.length); k++) '02:00:00:00:0$i:0$k'],
    'devices': devices,
  };
  return {
    'devices': [
      {
        'target': 'Switch bureau',
        'name': 'GS308E',
        'descr': 'Netgear GS308E 8-port Gigabit',
        'uptime_s': 41 * 86400,
        'ports': [
          port(1, inM: 62, outM: 8, macs: 14, devices: []),
          port(2, inM: 18, outM: 3, devices: ['NAS Synology']),
          port(3, inM: 1.2, outM: .4, devices: ['Poste de Marc']),
          port(4, inM: 2, outM: .5, macs: 6),
          port(5, inM: .1, outM: .02, devices: ['Imprimante'], speed: 100, errors: 3),
          port(6, inM: .6, outM: .1, devices: ['pve']),
          port(7, up: false),
          port(8, up: false),
        ],
      },
    ],
  };
}
