import 'dart:math' as math;

/// Données de démonstration : pour découvrir l'appli sans agent installé.
class Demo {
  static final _pending = <String>{'7c1e9a20b4d35f88'};
  static final _accepted = <String>{};
  static final _muted = <String>{'cible|Téléphone de Julie'};

  static dynamic call(String method, String path, [Map<String, dynamic>? body]) {
    if (path == '/api/alerts' && body != null) {
      final key = '${body['check']}|${body['target']}';
      body['alert'] == true ? _muted.remove(key) : _muted.add(key);
      return {'alert': body['alert']};
    }
    if (path == '/api/status') return _status();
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

  static Map<String, dynamic> _r(String check, String target, String status, String msg, [String? agent]) => {
    if (RegExp(r'(\d+(?:\.\d+)?) (%|ms|°C)').firstMatch(msg) case final m?) ...{
      'value': double.parse(m.group(1)!),
      'unit': m.group(2)!,
    },
    'check': check,
    'target': agent == null ? target : '[$agent] $target',
    'status': status,
    'message': msg,
    if (agent != null) 'labels': {'agent': agent},
  };

  static Map<String, dynamic> _status() => _applyMuted({
    'site': 'Maison (démo)',
    'host': 'pve',
    'collected_at': DateTime.now().toUtc().toIso8601String(),
    'results': [
      _r('resources', 'cpu', 'ok', 'CPU à 12 %'),
      _r('resources', 'ram', 'ok', 'RAM utilisée à 61 %'),
      _r('resources', 'disque /', 'ok', 'Disque / rempli à 42 %'),
      _r('proxmox', 'nœud pve', 'ok', 'En ligne depuis 23 j · CPU 9 % · RAM 58 %'),
      _r('proxmox', 'VM srv-plex (100)', 'ok', 'En marche · CPU 4 % · RAM 47 %'),
      _r('proxmox', 'VM win-ad (101)', 'ok', 'En marche · CPU 2 % · RAM 71 %'),
      _r('proxmox', 'LXC pihole (200)', 'ok', 'En marche · CPU 1 % · RAM 22 % · verrou : backup'),
      _r('proxmox', 'stockage local-lvm (pve)', 'warning', 'Rempli à 88 % (412.0 Go / 468.0 Go)'),
      _r('smart', 'WDC WD40EFRX (/dev/sda)', 'ok', 'Disque en bonne santé · 34 °C'),
      _r('smart', 'Samsung 980 (/dev/nvme0)', 'ok', 'Disque en bonne santé · 41 °C · usure 7 %'),
      _r('mises à jour', 'hôte pve', 'warning', '14 mise(s) à jour dont 3 de sécurité'),
      _r('cible', 'Box internet', 'ok', 'Joignable (1.2 ms)'),
      _r('cible', 'Borne Wi-Fi salon', 'ok', 'Joignable (2.8 ms)'),
      _r('cible', 'NAS Synology', 'critical', 'Injoignable (port 445, https://192.168.1.40:5001 (pas de réponse))'),
      _r('cible', 'Imprimante', 'ok', 'Joignable (6.1 ms)'),
      _r('cible', 'Téléphone de Julie', 'critical', 'Injoignable (ping)'),
      _r('resources', 'cpu', 'ok', 'CPU à 3 %', 'srv-docker'),
      _r('resources', 'ram', 'ok', 'RAM utilisée à 44 %', 'srv-docker'),
      _r('docker', 'plex', 'ok', 'En marche (Up 6 days (healthy))', 'srv-docker'),
      _r('docker', 'homeassistant', 'ok', 'En marche (Up 6 days)', 'srv-docker'),
      _r('docker', 'nextcloud', 'critical', 'Redémarre en boucle (Restarting (1) 12 seconds ago)', 'srv-docker'),
      _r('agent', 'agent srv-docker', 'ok', 'Agent joignable (5 mesures)', 'srv-docker'),
      _r('resources', 'cpu', 'ok', 'CPU à 18 %', 'srv-ad'),
      _r('resources', 'ram', 'ok', 'RAM utilisée à 71 %', 'srv-ad'),
      _r('services', 'services Windows', 'ok', '112 / 112 services automatiques en marche', 'srv-ad'),
      _r('mises à jour', 'hôte srv-ad', 'ok', 'Système à jour', 'srv-ad'),
      _r('agent', 'agent srv-ad', 'ok', 'Agent joignable (3 mesures)', 'srv-ad'),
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
