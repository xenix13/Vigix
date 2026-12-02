import '../models.dart';

/// Contenu du coffre synchronisé : les sites (jetons compris) et les suppressions,
/// datés pour que la modification la plus récente l'emporte entre deux applis.
class SyncData {
  final Map<String, Map<String, dynamic>> sites; // id → site (JSON)
  final Map<String, int> updated; // id → date de modification (ms)
  final Map<String, int> deleted; // id → date de suppression (ms)

  SyncData({Map<String, Map<String, dynamic>>? sites, Map<String, int>? updated, Map<String, int>? deleted})
    : sites = sites ?? {},
      updated = updated ?? {},
      deleted = deleted ?? {};

  factory SyncData.fromJson(Object? j) {
    final m = j is Map<String, dynamic> ? j : const <String, dynamic>{};
    final out = SyncData();
    for (final e in m['sites'] as List<dynamic>? ?? const []) {
      final s = Map<String, dynamic>.from(e as Map);
      final site = Map<String, dynamic>.from(s['site'] as Map);
      final id = site['id'] as String?;
      if (id == null) continue;
      out.sites[id] = site;
      out.updated[id] = (s['updated'] as num?)?.toInt() ?? 0;
    }
    (m['deleted'] as Map<String, dynamic>? ?? const {}).forEach((k, v) => out.deleted[k] = (v as num).toInt());
    return out;
  }

  Map<String, dynamic> toJson() {
    final ids = sites.keys.toList()..sort();
    final del = deleted.keys.toList()..sort();
    return {
      'v': 1,
      'sites': [
        for (final id in ids) {'site': sites[id], 'updated': updated[id] ?? 0},
      ],
      'deleted': {for (final id in del) id: deleted[id]},
    };
  }

  List<Site> toSites() => [for (final s in sites.values) Site.fromJson(s)];
}

/// Fusion de deux états : pour chaque site, la date la plus récente l'emporte
/// (modification ou suppression). Les suppressions de plus de 180 jours sont oubliées.
SyncData mergeSync(SyncData a, SyncData b, {DateTime? now}) {
  final out = SyncData();
  final ids = {...a.sites.keys, ...b.sites.keys, ...a.deleted.keys, ...b.deleted.keys};
  final forget = (now ?? DateTime.now()).subtract(const Duration(days: 180)).millisecondsSinceEpoch;
  for (final id in ids) {
    final ua = a.sites.containsKey(id) ? a.updated[id] ?? 0 : -1;
    final ub = b.sites.containsKey(id) ? b.updated[id] ?? 0 : -1;
    final del = [a.deleted[id] ?? -1, b.deleted[id] ?? -1].reduce((x, y) => x > y ? x : y);
    final best = ua >= ub ? a : b;
    final up = ua >= ub ? ua : ub;
    if (up >= 0 && up > del) {
      out.sites[id] = best.sites[id]!;
      out.updated[id] = up;
    } else if (del >= forget) {
      out.deleted[id] = del;
    }
  }
  return out;
}
