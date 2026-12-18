import 'i18n.dart';

/// Démo de l'écran Sécurité : inventaire du réseau et constats de Protect.
class DemoProtect {
  static final _approved = <String>{};
  static const _phone = '6a:3f:91:0c:22:e5';
  static const _plug = 'c4:5b:be:71:08:3a';

  static Map<String, dynamic> _d(String mac, String ip, String vendor, Duration age, {bool approved = true}) {
    final now = DateTime.now();
    return {
      'mac': mac,
      'ips': [ip],
      'vendor': vendor,
      'first': now.subtract(age).millisecondsSinceEpoch ~/ 1000,
      'last': now.subtract(const Duration(minutes: 1)).millisecondsSinceEpoch ~/ 1000,
      'approved': approved || _approved.contains(mac),
      'private': (int.parse(mac.substring(0, 2), radix: 16) & 2) != 0,
    };
  }

  static Map<String, dynamic> view() => {
    'enabled': true,
    'devices': [
      _d(_phone, '192.168.1.143', '', const Duration(minutes: 38), approved: false),
      _d(_plug, '192.168.1.87', 'Espressif', const Duration(hours: 5), approved: false),
      _d('00:11:32:8a:4e:10', '192.168.1.30', 'Synology', const Duration(days: 41)),
      _d('bc:24:11:5e:02:7a', '192.168.1.10', 'Proxmox', const Duration(days: 41)),
      _d('bc:24:11:9c:44:01', '192.168.1.20', 'Proxmox', const Duration(days: 41)),
      _d('e0:63:da:12:aa:01', '192.168.1.1', 'Ubiquiti', const Duration(days: 41)),
      _d('e0:63:da:12:bb:02', '192.168.1.2', 'Ubiquiti', const Duration(days: 41)),
      _d('f4:39:09:7b:10:c2', '192.168.1.60', 'HP', const Duration(days: 33)),
      _d('3a:8e:42:d1:05:6b', '192.168.1.112', '', const Duration(days: 12)),
      _d('a4:83:e7:20:51:9f', '192.168.1.101', 'Apple', const Duration(days: 9)),
    ],
  };

  /// Résultats du module, ajoutés à /api/status.
  static List<Map<String, dynamic>> results() => [
    {
      'check': 'protect',
      'target': 'Surveillance du réseau',
      'status': 'ok',
      'message': tr('10 appareils vus cette semaine'),
      'labels': {'kind': 'summary', 'learning': 'false', 'new': '${2 - _approved.length}'},
    },
    if (!_approved.contains(_phone))
      {
        'check': 'protect',
        'target': 'Nouvel appareil $_phone',
        'status': 'ok',
        'message': tr(
          'Jamais vu avant : 192.168.1.143, adresse privée (téléphone ou tablette ?), arrivé il y a 38 min.',
        ),
        'labels': {'kind': 'new_device', 'mac': _phone, 'ip': '192.168.1.143', 'vendor': '', 'no_alert': 'true'},
      },
    if (!_approved.contains(_plug))
      {
        'check': 'protect',
        'target': 'Nouvel appareil $_plug',
        'status': 'ok',
        'message': tr('Jamais vu avant : 192.168.1.87, Espressif, arrivé il y a 5 h.'),
        'labels': {'kind': 'new_device', 'mac': _plug, 'ip': '192.168.1.87', 'vendor': 'Espressif', 'no_alert': 'true'},
      },
    {
      'check': 'protect',
      'target': 'Conflit d\'adresse 192.168.1.50',
      'status': 'warning',
      'message': tr(
        '192.168.1.50 est utilisée à tour de rôle par 3c:52:82:10:aa:01 et 9c:b6:d0:44:12:7e : deux appareils ont la même adresse IP (adresse fixe en double, ou usurpation).',
      ),
      'labels': {'kind': 'ip_conflict', 'ip': '192.168.1.50', 'macs': '3c:52:82:10:aa:01,9c:b6:d0:44:12:7e'},
    },
    {
      'check': 'protect',
      'target': 'Serveur DHCP',
      'status': 'ok',
      'message': tr('Seul le serveur habituel répond : 192.168.1.1'),
      'labels': {'kind': 'dhcp'},
    },
    {
      'check': 'protect',
      'target': 'Résolution DNS',
      'status': 'ok',
      'message': tr('Réponses cohérentes'),
      'labels': {'kind': 'dns'},
    },
  ];

  static Map<String, dynamic> approve(String mac) {
    _approved.add(mac);
    return {'ok': true};
  }
}
