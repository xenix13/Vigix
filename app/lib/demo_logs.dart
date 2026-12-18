import 'dart:math';

/// Journaux du site de démonstration (même format que /api/logs).
class DemoLogs {
  static List<Map<String, dynamic>>? _all;

  /// Règles de classement de l'utilisateur (démo : en mémoire).
  static List<Map<String, dynamic>> rules = [];

  static const categories = [
    'Sécurité',
    'Système',
    'Réseau',
    'Sauvegardes',
    'Matériel',
    'Mises à jour',
    'Applications',
    'Autres',
  ];

  /// Classement simplifié (le vrai est fait par l'agent).
  static String categorize(Map<String, dynamic> e) {
    final hay = '${e['m']} ${e['s']}'.toLowerCase();
    for (final r in rules) {
      final words = [for (final w in r['keywords'] as List? ?? []) '$w'.toLowerCase()];
      final ids = [for (final i in r['event_ids'] as List? ?? []) '$i'];
      final srcs = [for (final i in r['sources'] as List? ?? []) '$i'.toLowerCase()];
      if (words.isNotEmpty && !words.any(hay.contains)) continue;
      if (ids.isNotEmpty && !ids.contains((e['f'] as Map?)?['événement'])) continue;
      if (srcs.isNotEmpty && !srcs.contains('${e['s']}'.toLowerCase())) continue;
      return r['category'] as String;
    }
    final s = '${e['s']}';
    return switch (s) {
      'sshd' || 'Microsoft-Windows-Security-Auditing' || 'firewall' => 'Sécurité',
      'Hyper Backup' => 'Sauvegardes',
      'smartd' => 'Matériel',
      'dhcpd' => 'Réseau',
      'dockerd' || 'jellyfin' => 'Applications',
      'kernel' when hay.contains('ata') || hay.contains('secteur') => 'Matériel',
      'kernel' when hay.contains('link') || hay.contains('lien') => 'Réseau',
      _ when hay.contains('windows update') => 'Mises à jour',
      _ => 'Système',
    };
  }

  static List<Map<String, dynamic>> _entries() {
    if (_all != null) return _all!;
    final now = DateTime.now().millisecondsSinceEpoch;
    final r = Random(42);
    final out = <Map<String, dynamic>>[];
    void add(int minAgo, int l, String h, String s, String m, [Map<String, String> f = const {}, int sec = 0]) =>
        out.add({'t': now - minAgo * 60000 - sec * 1000, 'l': l, 'h': h, 's': s, 'm': m, 'f': f});

    // Bruit de fond sur 24 h.
    const routine = [
      ('pve', 'sshd', 'Connexion par clé acceptée pour root depuis 192.168.1.20', {'unité': 'ssh.service'}),
      ('pve', 'pvestatd', 'Statistiques des stockages mises à jour', {'unité': 'pvestatd.service'}),
      ('srv-docker', 'dockerd', 'Conteneur jellyfin : vérification de santé réussie', {'unité': 'docker.service'}),
      ('srv-docker', 'jellyfin', 'Transcodage démarré pour TV salon : 1080p HEVC → 720p H.264', <String, String>{}),
      (
        'NAS Synology',
        'Hyper Backup',
        'Tâche « Photos vers cloud » terminée : 1 284 fichiers',
        {'expéditeur': '192.168.1.30'},
      ),
      (
        'srv-ad',
        'Service Control Manager',
        'Le service Windows Update est entré dans l\'état : arrêté.',
        {'événement': '7036'},
      ),
      ('Freebox', 'dhcpd', 'Bail DHCP attribué à 192.168.1.64 (iPhone)', {'expéditeur': '192.168.1.254'}),
    ];
    for (var i = 0; i < 380; i++) {
      final x = routine[r.nextInt(routine.length)];
      add(50 + r.nextInt(23 * 60), 6, x.$1, x.$2, x.$3, x.$4, r.nextInt(60));
    }
    for (var i = 0; i < 40; i++) {
      add(
        50 + r.nextInt(23 * 60),
        4,
        'pve',
        'smartd',
        'Disque logique 1 (Smart Array P420i) : température ${49 + r.nextInt(5)} °C',
      );
    }
    // Ce qui se passe en ce moment.
    for (var i = 0; i < 14; i++) {
      add(
        42,
        3,
        'srv-ad',
        'Microsoft-Windows-Security-Auditing',
        'Échec d\'ouverture de session pour « administrateur » depuis 192.168.1.77',
        {
          'événement': '4625',
          'journal': 'Security',
          'audit': 'échec',
          'détail': 'Type d\'ouverture de session : 3 (réseau)\nPoste source : PORTABLE-SALON',
        },
        i * 3,
      );
    }
    for (var i = 0; i < 3; i++) {
      add(
        21,
        4,
        'Freebox',
        'firewall',
        'Connexion sortante inhabituelle bloquée : 192.168.1.42 (Caméra) → 103.4.5.6:7000',
        {'expéditeur': '192.168.1.254', 'facility': 'local0'},
        i * 40,
      );
    }
    for (var i = 0; i < 6; i++) {
      add(6, 3, 'NAS Synology', 'kernel', 'ata3.00 : erreur de lecture irrécupérable, secteur 1 873 220 112', {
        'expéditeur': '192.168.1.30',
      }, 20 - i);
    }
    add(5, 2, 'NAS Synology', 'kernel', 'md2 : disque /dev/sdc retiré de la grappe RAID 5, grappe dégradée', {
      'expéditeur': '192.168.1.30',
      'grappe': 'md2 · RAID 5 · 3/4 disques',
    });
    add(
      4,
      3,
      'pve',
      'pvedaemon',
      'Sauvegarde de la VM 104 (srv-jellyfin) échouée : le stockage « nas-backup » ne répond pas',
      {'unité': 'pvedaemon.service', 'pid': '2231', 'tâche': 'UPID:pve:000008B7:vzdump:104'},
    );
    out.sort((a, b) => (b['t'] as int).compareTo(a['t'] as int));
    return _all = out;
  }

  static int _rank(int l) => l <= 2 ? 0 : (l == 3 ? 1 : (l == 4 ? 2 : (l <= 6 ? 3 : 4)));
  static const _classes = ['crit', 'err', 'warn', 'info', 'debug'];

  /// Filtre minimal : niveau:, hôte:, mots libres.
  static bool Function(Map<String, dynamic>) _filter(String q) {
    final levels = <int>{}, hosts = <String>{}, cats = <String>{}, terms = <String>[];
    for (final tok in RegExp(r'\S*"[^"]*"\S*|\S+').allMatches(q).map((m) => m.group(0)!)) {
      final i = tok.indexOf(':');
      final key = i > 0 ? tok.substring(0, i).toLowerCase() : '';
      final vals = i > 0
          ? tok.substring(i + 1).replaceAll('"', '').split(',').where((v) => v.isNotEmpty)
          : const <String>[];
      if (key == 'niveau') {
        for (final v in vals) {
          final plus = v.endsWith('+');
          final name = v.replaceAll('+', '');
          final c = {'critique': 0, 'erreur': 1, 'avert': 2, 'info': 3, 'debug': 4}[name];
          if (c == null) continue;
          for (var k = plus ? 0 : c; k <= c; k++) {
            levels.add(k);
          }
        }
      } else if (key == 'hôte' || key == 'hote' || key == 'host') {
        hosts.addAll(vals.map((v) => v.toLowerCase()));
      } else if (key == 'cat') {
        cats.addAll(vals);
      } else {
        terms.add(tok.replaceAll('"', '').toLowerCase());
      }
    }
    return (e) {
      if (levels.isNotEmpty && !levels.contains(_rank(e['l'] as int))) return false;
      if (hosts.isNotEmpty && !hosts.contains((e['h'] as String).toLowerCase())) return false;
      if (cats.isNotEmpty && !cats.contains(categorize(e))) return false;
      final hay = '${e['m']} ${e['s']} ${e['h']}'.toLowerCase();
      return terms.every(hay.contains);
    };
  }

  static Map<String, dynamic> search(Map<String, String> p) {
    final now = DateTime.now().millisecondsSinceEpoch;
    final until = int.tryParse(p['until'] ?? '') ?? now;
    final since = int.tryParse(p['since'] ?? '') ?? until - 86400000;
    final limit = int.tryParse(p['limit'] ?? '') ?? 200;
    final match = _filter(p['q'] ?? '');
    final found = _entries().where((e) => (e['t'] as int) >= since && (e['t'] as int) < until && match(e)).toList();
    final levels = {for (final c in _classes) c: 0};
    final hosts = <String, int>{};
    final cats = <String, int>{};
    final hist = [
      for (var i = 0; i < 48; i++) {'t': since + (until - since) * i ~/ 48, 'crit': 0, 'err': 0, 'warn': 0, 'info': 0},
    ];
    for (final e in found) {
      final c = _classes[_rank(e['l'] as int)];
      levels[c] = levels[c]! + 1;
      final cat = categorize(e);
      cats[cat] = (cats[cat] ?? 0) + 1;
      hosts[e['h'] as String] = (hosts[e['h']] ?? 0) + 1;
      final i = ((e['t'] as int) - since) * 48 ~/ max(1, until - since);
      if (i >= 0 && i < 48 && c != 'debug') hist[i][c] = (hist[i][c] as int) + 1;
    }
    final grouped = <Map<String, dynamic>>[];
    for (final e in found) {
      final last = grouped.isEmpty ? null : grouped.last;
      if (last != null && last['h'] == e['h'] && last['s'] == e['s'] && last['m'] == e['m']) {
        last['n'] = (last['n'] as int) + 1;
        last['first'] = e['t'];
        continue;
      }
      if (grouped.length == limit) break;
      grouped.add({...e, 'n': 1, 'first': e['t'], 'c': categorize(e)});
    }
    final shown = grouped.fold<int>(0, (a, e) => a + (e['n'] as int));
    final hostList = hosts.entries.toList()..sort((a, b) => b.value.compareTo(a.value));
    return {
      'entries': grouped,
      'total': found.length,
      'levels': levels,
      'hosts': [
        for (final h in hostList) {'name': h.key, 'n': h.value},
      ],
      'hist': hist,
      'more': found.length > shown,
      'errors': <String, String>{},
      'categories': cats,
    };
  }

  /// Résumé (all=1) : messages regroupés par équipement, source et texte.
  static Map<String, dynamic> summary(Map<String, String> p) {
    final now = DateTime.now().millisecondsSinceEpoch;
    final until = int.tryParse(p['until'] ?? '') ?? now;
    final since = int.tryParse(p['since'] ?? '') ?? until - 86400000;
    final match = _filter(p['q'] ?? '');
    final acc = <String, Map<String, dynamic>>{};
    for (final e in _entries().where((e) => (e['t'] as int) >= since && (e['t'] as int) < until && match(e))) {
      final key = '${e['h']}|${e['s']}|${e['m']}';
      final cur = acc[key];
      final t = e['t'] as int;
      if (cur == null) {
        acc[key] = {
          'h': e['h'],
          's': e['s'],
          'text': e['m'],
          'example': e['m'],
          'n': 1,
          'l': e['l'],
          'first': t,
          'last': t,
          'c': categorize(e),
        };
      } else {
        cur['n'] = (cur['n'] as int) + 1;
        cur['first'] = min(cur['first'] as int, t);
        cur['last'] = max(cur['last'] as int, t);
        cur['l'] = min(cur['l'] as int, e['l'] as int);
      }
    }
    final out = acc.values.toList()
      ..sort((a, b) {
        final l = (a['l'] as int).compareTo(b['l'] as int);
        return l != 0 ? l : (b['n'] as int).compareTo(a['n'] as int);
      });
    return {'patterns': out.take(60).toList()};
  }

  static Map<String, dynamic> patterns(Map<String, String> p) => {
    'patterns': [
      {
        'h': 'srv-ad',
        's': 'Microsoft-Windows-Security-Auditing',
        'text': 'Échec d\'ouverture de session pour «*» depuis *',
        'n': 14,
        'l': 3,
        'example': 'Échec d\'ouverture de session pour « administrateur » depuis 192.168.1.77',
      },
      {
        'h': 'NAS Synology',
        's': 'kernel',
        'text': 'ata* : erreur de lecture irrécupérable, secteur *',
        'n': 6,
        'l': 3,
        'example': 'ata3.00 : erreur de lecture irrécupérable, secteur 1 873 220 112',
      },
      {
        'h': 'pve',
        's': 'smartd',
        'text': 'Disque logique * (Smart Array P*i) : température * °C',
        'n': 40,
        'l': 4,
        'example': 'Disque logique 1 (Smart Array P420i) : température 52 °C',
      },
      {
        'h': 'Freebox',
        's': 'firewall',
        'text': 'Connexion sortante inhabituelle bloquée : * (Caméra) → *',
        'n': 3,
        'l': 4,
        'example': 'Connexion sortante inhabituelle bloquée : 192.168.1.42 (Caméra) → 103.4.5.6:7000',
      },
    ],
  };
}
