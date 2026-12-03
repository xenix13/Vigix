import 'dart:math';

/// Flux du site de démonstration (même format que /api/flows).
class DemoFlows {
  static final _r = Random();

  // a, b, a→b, b→a (octets par seconde), port
  static const _base = [
    ('155.133.248.10', '192.168.1.70', 6.2e6, 9e4, 443), // Steam → poste de Marc
    ('192.168.1.20', '86.242.17.4', 1.1e6, 3e4, 32400), // Plex à distance
    ('192.168.1.70', '192.168.1.10', 1.8e5, 2.4e6, 8006), // interface Proxmox, transferts
    ('192.168.1.10', '192.168.1.40', 0.0, 0.0, 445), // NAS injoignable : rien
    ('192.168.1.21', '52.97.146.2', 4e4, 2.2e5, 443), // Microsoft 365
    ('1.1.1.1', '192.168.1.53', 9e3, 4e3, 53), // DNS
    ('192.168.1.70', '192.168.1.60', 2.5e5, 2e3, 9100), // impression
    ('192.168.1.11', '192.168.1.10', 6e3, 3e3, 443), // iLO
    ('104.16.12.4', '192.168.1.20', 3.4e5, 1.2e5, 443), // Cloudflare
  ];

  static Map<String, dynamic> view() {
    final now = DateTime.now().millisecondsSinceEpoch;
    double j(double v) => v * (0.75 + _r.nextDouble() * 0.5);
    final pairs = [
      for (final p in _base)
        if (p.$3 + p.$4 > 0) {'a': p.$1, 'b': p.$2, 'ab': j(p.$3), 'ba': j(p.$4), 'proto': 6, 'port': p.$5},
    ];
    var wanIn = 0.0, wanOut = 0.0;
    for (final p in pairs) {
      final pa = !(p['a'] as String).startsWith('192.168.'), pb = !(p['b'] as String).startsWith('192.168.');
      if (pa && !pb) {
        wanIn += p['ab'] as double;
        wanOut += p['ba'] as double;
      } else if (pb && !pa) {
        wanIn += p['ba'] as double;
        wanOut += p['ab'] as double;
      }
    }
    final rnd = Random(3);
    return {
      'at': now,
      'sources': [
        {'name': 'NetFlow 192.168.1.1', 'kind': 'netflow', 'last': now},
        {'name': 'Connexions de cette machine', 'kind': 'conntrack', 'last': now},
      ],
      'pairs': pairs,
      'wan': {'in': wanIn, 'out': wanOut},
      'hist': [
        for (var i = 60; i > 0; i--)
          {
            't': now - i * 60000,
            'in': 4e6 + rnd.nextDouble() * 4e6 + (i < 20 ? 3e6 : 0),
            'out': 8e5 + rnd.nextDouble() * 9e5,
          },
      ],
      'top': [
        for (final p in _base)
          if (p.$3 + p.$4 > 0) {'a': p.$1, 'b': p.$2, 'ab': p.$3 * 2400, 'ba': p.$4 * 2400, 'proto': 6, 'port': p.$5},
      ],
      'names': {
        '155.133.248.10': 'cache8-par1.steamcontent.com',
        '86.242.17.4': 'lfbn-mar-1-17-4.w86-242.abo.wanadoo.fr',
        '52.97.146.2': 'outlook.office365.com',
        '1.1.1.1': 'one.one.one.one',
        '104.16.12.4': 'cloudflare.com',
      },
    };
  }
}
