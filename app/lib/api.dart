import 'dart:convert';

import 'models.dart';
import 'net/pinned_stub.dart' if (dart.library.io) 'net/pinned_io.dart';
import 'demo.dart';

export 'net/pinned_stub.dart' if (dart.library.io) 'net/pinned_io.dart' show VigixException;

/// Client de l'API d'un agent ou d'un hub Vigix.
class VigixApi {
  final Site site;
  const VigixApi(this.site);

  Future<dynamic> _call(String method, String path) async {
    if (site.demo) return Demo.call(method, path);
    final (code, body) = await pinnedRequest(
      method,
      Uri.parse('${site.url}$path'),
      token: site.token,
      fingerprint: site.fingerprint,
    );
    if (code == 401) throw const VigixException('Jeton refusé : refais l\'appairage avec « vigix pair ».');
    if (code == 404) throw const VigixException('Fonction indisponible : cet agent n\'est pas le hub du site.');
    if (code >= 300) throw VigixException('Erreur de l\'agent (HTTP $code).');
    return body.isEmpty ? null : jsonDecode(body);
  }

  Future<SiteStatus> status() async => SiteStatus.fromJson(await _call('GET', '/api/status') as Map<String, dynamic>);

  Future<List<Member>> agents() async => ((await _call('GET', '/api/agents') as List<dynamic>?) ?? [])
      .map((e) => Member.fromJson(e as Map<String, dynamic>))
      .toList();

  /// Historique des valeurs chiffrées. agent : nom de la machine, « - » pour le hub, null pour tout.
  Future<List<HistorySeries>> history({String? agent, String? check, int hours = 1, int points = 120}) async {
    final q = <String, String>{'hours': '$hours', 'points': '$points', 'agent': ?agent, 'check': ?check};
    final path = '/api/history?${Uri(queryParameters: q).query}';
    final list = await _call('GET', path) as List<dynamic>? ?? [];
    return list.map((e) => HistorySeries.fromJson(e as Map<String, dynamic>)).toList();
  }

  Future<void> accept(String id) => _call('POST', '/api/agents/$id/accept');

  Future<void> remove(String id) => _call('DELETE', '/api/agents/$id');
}
