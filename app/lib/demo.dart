/// Données de démonstration : pour découvrir l'appli sans agent installé.
class Demo {
  static final _pending = <String>{'7c1e9a20b4d35f88'};
  static final _accepted = <String>{};

  static dynamic call(String method, String path) {
    if (path == '/api/status') return _status();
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
    'check': check,
    'target': agent == null ? target : '[$agent] $target',
    'status': status,
    'message': msg,
    if (agent != null) 'labels': {'agent': agent},
  };

  static Map<String, dynamic> _status() => {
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
      _r('resources', 'cpu', 'ok', 'CPU à 3 %', 'srv-docker'),
      _r('resources', 'ram', 'ok', 'RAM utilisée à 44 %', 'srv-docker'),
      _r('docker', 'plex', 'ok', 'En marche (Up 6 days (healthy))', 'srv-docker'),
      _r('docker', 'homeassistant', 'ok', 'En marche (Up 6 days)', 'srv-docker'),
      _r('docker', 'nextcloud', 'critical', 'Redémarre en boucle (Restarting (1) 12 seconds ago)', 'srv-docker'),
      _r('agent', 'agent srv-docker', 'ok', 'Agent joignable (5 mesures)', 'srv-docker'),
      _r('resources', 'cpu', 'ok', 'CPU à 18 %', 'srv-ad'),
      _r('services', 'services Windows', 'ok', '112 / 112 services automatiques en marche', 'srv-ad'),
      _r('mises à jour', 'hôte srv-ad', 'ok', 'Système à jour', 'srv-ad'),
      _r('agent', 'agent srv-ad', 'ok', 'Agent joignable (3 mesures)', 'srv-ad'),
    ],
  };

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
