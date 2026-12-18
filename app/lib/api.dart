import 'dart:convert';

import 'models.dart';
import 'net/pinned_stub.dart' if (dart.library.io) 'net/pinned_io.dart';
import 'net/p2p_stub.dart' if (dart.library.io) 'net/p2p.dart';
import 'demo.dart';
import 'i18n.dart';

export 'net/pinned_stub.dart' if (dart.library.io) 'net/pinned_io.dart' show VigixException;

/// Fonction non incluse dans l'offre du site (réponse 402 de l'agent).
class LockedFeature extends VigixException {
  final String feature; // network | protect | stack
  const LockedFeature(super.message, this.feature);
}

/// Client de l'API d'un agent ou d'un hub Vigix.
class VigixApi {
  final Site site;
  const VigixApi(this.site);

  /// Dernière adresse qui a répondu, par site (le temps que l'appli est ouverte).
  static final Map<String, String> _working = {};

  /// Adresse utilisée pour le dernier échange réussi (« p2p » : liaison directe à distance).
  static String? activeUrl(Site site) => _working[site.id];

  /// Valeur d'activeUrl quand l'appli passe par l'accès distant pair-à-pair.
  static const p2p = 'p2p';

  Future<(int, String)?> _viaP2P(String method, String path, String? payload) async {
    if (!P2PTransport.supported || !site.hasPush) return null;
    try {
      final r = await P2PTransport.request(site, method, path, payload);
      _working[site.id] = p2p;
      return r;
    } catch (_) {
      return null;
    }
  }

  Future<dynamic> _call(String method, String path, {Map<String, dynamic>? payload}) async {
    if (site.demo) return Demo.call(method, path, payload);
    final urls = site.urls;
    final preferred = _working[site.id];
    if (preferred != null && urls.remove(preferred)) urls.insert(0, preferred);

    final body = payload == null ? null : jsonEncode(payload);
    late (int, String) resp;
    VigixException? last;
    // Déjà relié à distance : on continue par la liaison directe.
    if (preferred == p2p && P2PTransport.isOpen(site)) {
      final r = await _viaP2P(method, path, body);
      if (r != null) return _decode(r);
    }
    for (final base in urls) {
      try {
        resp = await pinnedRequest(
          method,
          Uri.parse('$base$path'),
          token: site.token,
          fingerprints: site.fingerprints,
          payload: body,
        );
        _working[site.id] = base;
        last = null;
        break;
      } on VigixException catch (e) {
        last = e;
        if (!e.unreachable) rethrow; // certificat inattendu : jamais de bascule silencieuse
      }
    }
    if (last != null) {
      // Hors du réseau local : connexion directe au hub par le canal chiffré.
      final r = await _viaP2P(method, path, body);
      if (r != null) return _decode(r);
      final local = urls.length > 1 ? tr('Aucune des {0} adresses du site ne répond.', [urls.length]) : last.message;
      final remote = !site.hasPush
          ? tr('Pas d\'accès distant pour ce site (refais l\'appairage avec « vigix pair » pour l\'activer).')
          : P2PTransport.lastError[site.id] == null
          ? ''
          : tr('Accès distant : {0}.', [P2PTransport.lastError[site.id]]);
      throw VigixException([local, remote].where((s) => s.isNotEmpty).join('\n'), unreachable: true);
    }
    if (preferred == p2p) P2PTransport.closeSite(site); // de retour sur le réseau local
    return _decode(resp);
  }

  /// Essaie l'accès distant seul (comme hors du réseau local) ; renvoie la durée.
  Future<Duration> testRemote() async {
    if (!site.hasPush) {
      throw VigixException(tr('Pas d\'accès distant pour ce site : refais l\'appairage avec « vigix pair ».'));
    }
    if (!P2PTransport.supported) throw VigixException(tr('Accès distant indisponible sur cette plateforme.'));
    P2PTransport.closeSite(site);
    final sw = Stopwatch()..start();
    try {
      final r = await P2PTransport.request(site, 'GET', '/api/status', null);
      _decode(r);
      return sw.elapsed;
    } catch (e) {
      throw VigixException(P2PTransport.lastError[site.id] ?? '$e');
    } finally {
      P2PTransport.closeSite(site); // retour au réseau local si possible
    }
  }

  dynamic _decode((int, String) resp) {
    final (code, body) = resp;
    if (code == 401) throw VigixException(tr('Jeton refusé : refais l\'appairage avec « vigix pair ».'));
    if (code == 404 || code == 405) {
      throw VigixException(tr('Fonction indisponible : mets à jour l\'agent, ou ce n\'est pas le hub du site.'));
    }
    if (code == 402) {
      final j = jsonDecode(body) as Map?;
      throw LockedFeature('${j?['error'] ?? tr('Non inclus dans l\'offre du site.')}', '${j?['feature'] ?? ''}');
    }
    if (code == 400) {
      final msg = (jsonDecode(body) as Map?)?['error'];
      throw VigixException(msg is String ? msg : tr('Requête refusée par l\'agent.'));
    }
    if (code >= 300) throw VigixException(tr('Erreur de l\'agent (HTTP {0}).', [code]));
    return body.isEmpty ? null : jsonDecode(body);
  }

  Future<SiteStatus> status() async => SiteStatus.fromJson(await _call('GET', '/api/status') as Map<String, dynamic>);

  Future<List<Member>> agents() async => ((await _call('GET', '/api/agents') as List<dynamic>?) ?? [])
      .map((e) => Member.fromJson(e as Map<String, dynamic>))
      .toList();

  /// Historique des valeurs chiffrées. agent : nom de la machine, « - » pour le hub, null pour tout.
  /// Échanges réseau en direct (débits entre adresses, trafic Internet).
  Future<FlowView> flows() async {
    final j = await _call('GET', '/api/flows') as Map<String, dynamic>?;
    return j == null ? const FlowView() : FlowView.fromJson(j);
  }

  /// Adresses publiques situées sur le globe.
  /// Position du site sur le globe (null : position déduite de l'adresse publique).
  Future<void> setHome(({double lat, double lon, String city})? p) =>
      _call('PUT', '/api/geo/home', payload: p == null ? {'auto': true} : {'lat': p.lat, 'lon': p.lon, 'city': p.city});

  Future<GeoView> geo() async {
    final j = await _call('GET', '/api/geo') as Map<String, dynamic>?;
    return j == null ? const GeoView() : GeoView.fromJson(j);
  }

  /// Le hub répond de nouveau en direct à cette adresse : on la privilégie et on
  /// ferme l'accès distant devenu inutile.
  static void useDirect(Site site, String url) {
    if (_working[site.id] == p2p) P2PTransport.closeSite(site);
    _working[site.id] = url;
  }

  /// Adresses actuelles de l'agent sur son réseau local.
  Future<List<String>> addresses() async {
    final j = await _call('GET', '/api/info') as Map<String, dynamic>?;
    return [for (final a in j?['addresses'] as List<dynamic>? ?? []) '$a'];
  }

  /// Le hub appairé (et lui seul : son certificat) répond-il directement à cette adresse ?
  Future<bool> answersAt(String base) async {
    if (site.demo) return false;
    try {
      final (code, _) = await pinnedRequest(
        'GET',
        Uri.parse('$base/api/health'),
        token: site.token,
        fingerprints: [site.fingerprint],
      ).timeout(const Duration(seconds: 6));
      return code == 200;
    } catch (_) {
      return false;
    }
  }

  /// Langue des messages, alertes et rapports des agents du site (fr ou en) ; null si l'agent est trop ancien.
  Future<String?> language() async {
    try {
      final j = await _call('GET', '/api/language?local=1') as Map<String, dynamic>;
      return j['language'] as String?;
    } on LockedFeature {
      rethrow;
    } catch (_) {
      return null;
    }
  }

  /// Règle la langue sur tout le site ; renvoie les machines qui n'ont pas pu être réglées.
  Future<List<String>> setLanguage(String lang) async {
    final j = await _call('PUT', '/api/language', payload: {'language': lang}) as Map<String, dynamic>;
    return [
      for (final a in j['agents'] as List<dynamic>? ?? [])
        if (((a as Map<String, dynamic>)['error'] as String? ?? '').isNotEmpty) a['host'] as String,
    ];
  }

  /// Envoi des journaux (syslog ou Graylog) : réglage et état, sur tous les agents du site.
  Future<ForwardView> logForward() async =>
      ForwardView.fromJson(await _call('GET', '/api/logs/forward') as Map<String, dynamic>);

  /// Règle (ou arrête, si [config] est null) l'envoi des journaux sur tout le site.
  Future<ForwardView> setLogForward(ForwardConfig? config) async => ForwardView.fromJson(
    await _call('PUT', '/api/logs/forward', payload: config?.toJson() ?? {'disabled': true}) as Map<String, dynamic>,
  );

  /// Équipements interrogés en SNMP, avec leurs ports.
  Future<List<SnmpDevice>> snmp({String? target}) async {
    final q = target == null ? '' : '?target=${Uri.encodeQueryComponent(target)}';
    final j = await _call('GET', '/api/snmp$q') as Map<String, dynamic>?;
    return [for (final d in j?['devices'] as List<dynamic>? ?? []) SnmpDevice.fromJson(d as Map<String, dynamic>)];
  }

  /// Active (ou règle) le SNMP d'un appareil. v2c : communauté ; v3 : utilisateur et mots de passe.
  Future<void> setSnmp(String target, Map<String, Object?> settings) =>
      _call('PUT', '/api/snmp', payload: {'target': target, ...settings});

  Future<void> disableSnmp(String target) => _call('PUT', '/api/snmp', payload: {'target': target, 'disable': true});

  /// Historique des incidents (jusqu'à 90 jours), du plus récent au plus ancien.
  Future<List<HistoryEvent>> events({int days = 30, String? target}) async {
    final q = 'days=$days${target == null ? '' : '&target=${Uri.encodeQueryComponent(target)}'}';
    final j = await _call('GET', '/api/events?$q') as Map<String, dynamic>?;
    return [for (final e in j?['events'] as List<dynamic>? ?? []) HistoryEvent.fromJson(e as Map<String, dynamic>)];
  }

  /// Pannes en cours avec leur cause probable (vide si tout répond).
  Future<List<Incident>> diagnostic() async {
    final j = await _call('GET', '/api/diagnostic') as Map<String, dynamic>?;
    return [for (final i in j?['incidents'] as List<dynamic>? ?? []) Incident.fromJson(i as Map<String, dynamic>)];
  }

  /// Contrôle approfondi des sauvegardes de tout le site (offre Entreprise).
  Future<BackupsView> backups() async {
    final j = await _call('GET', '/api/backups') as Map<String, dynamic>?;
    return j == null ? const BackupsView() : BackupsView.fromJson(j);
  }

  /// Rapports mensuels disponibles (offre Entreprise).
  Future<ReportsList> reports() async =>
      ReportsList.fromJson(await _call('GET', '/api/reports') as Map<String, dynamic>? ?? const {});

  Future<ReportSummary> report(String month) async =>
      ReportSummary.fromJson(await _call('GET', '/api/reports/$month') as Map<String, dynamic>);

  /// Envoie le rapport d'un mois par e-mail, tout de suite.
  Future<void> sendReport(String month) => _call('POST', '/api/reports/$month/send');

  /// Sécurité du réseau : appareils vus par le hub.
  Future<ProtectView> protect() async {
    final j = await _call('GET', '/api/protect') as Map<String, dynamic>?;
    return j == null ? const ProtectView() : ProtectView.fromJson(j);
  }

  /// Reconnaît un appareil : son alerte « nouvel appareil » disparaît.
  Future<void> approveDevice(String mac) => _call('POST', '/api/protect/approve', payload: {'mac': mac});

  /// Recherche dans les journaux du site (le hub rassemble ceux de tous les agents).
  Future<LogResult> logs({String query = '', DateTime? since, DateTime? until, int limit = 200}) async {
    final q = <String, String>{
      'q': query,
      if (since != null) 'since': '${since.millisecondsSinceEpoch}',
      if (until != null) 'until': '${until.millisecondsSinceEpoch}',
      'limit': '$limit',
    };
    final j = await _call('GET', '/api/logs?${Uri(queryParameters: q).query}') as Map<String, dynamic>?;
    return j == null ? const LogResult() : LogResult.fromJson(j);
  }

  /// Messages les plus fréquents de la période.
  /// Messages fréquents ; all : résumé complet (aussi les messages vus une seule fois).
  Future<List<LogPattern>> logPatterns({String query = '', DateTime? since, DateTime? until, bool all = false}) async {
    final q = <String, String>{
      'q': query,
      if (all) 'all': '1',
      if (since != null) 'since': '${since.millisecondsSinceEpoch}',
      if (until != null) 'until': '${until.millisecondsSinceEpoch}',
    };
    final j = await _call('GET', '/api/logs/patterns?${Uri(queryParameters: q).query}') as Map<String, dynamic>?;
    return [for (final p in j?['patterns'] as List<dynamic>? ?? []) LogPattern.fromJson(p as Map<String, dynamic>)];
  }

  /// Catégories des journaux et règles de classement de l'utilisateur.
  Future<LogCategories> logCategories() async {
    final j = await _call('GET', '/api/logs/categories') as Map<String, dynamic>?;
    return j == null ? const LogCategories() : LogCategories.fromJson(j);
  }

  /// Enregistre les règles (transmises par le hub à tous les agents du site).
  Future<LogCategories> setLogRules(List<LogRule> rules) async {
    final j = await _call(
      'PUT',
      '/api/logs/categories',
      payload: {
        'rules': [for (final r in rules) r.toJson()],
      },
    );
    return LogCategories.fromJson(j as Map<String, dynamic>);
  }

  Future<List<HistorySeries>> history({String? agent, String? check, int hours = 1, int points = 120}) async {
    final q = <String, String>{'hours': '$hours', 'points': '$points', 'agent': ?agent, 'check': ?check};
    final path = '/api/history?${Uri(queryParameters: q).query}';
    final list = await _call('GET', path) as List<dynamic>? ?? [];
    return list.map((e) => HistorySeries.fromJson(e as Map<String, dynamic>)).toList();
  }

  /// Active ou coupe les alertes d'un élément.
  Future<void> setAlert(Result r, bool alert) =>
      _call('PUT', '/api/alerts', payload: {'check': r.check, 'target': r.target, 'alert': alert});

  /// Liens « branché sur » de la vue physique ; vide si l'agent est trop ancien.
  /// Ceux indiqués à la main l'emportent sur ceux lus dans les switchs (SNMP).
  Future<Map<String, String>> uplinks() async {
    try {
      final j = await _call('GET', '/api/map') as Map<String, dynamic>?;
      final manual = ((j?['uplinks'] as Map<String, dynamic>?) ?? {}).map((k, v) => MapEntry(k, '$v'));
      final auto = (j?['auto'] as Map<String, dynamic>?) ?? {};
      return {
        for (final e in auto.entries)
          if ((e.value as Map<String, dynamic>?)?['parent'] case final String p) e.key: p,
        ...manual,
      };
    } on VigixException catch (e) {
      if (e.unreachable) rethrow;
      return {};
    }
  }

  /// Indique sur quel équipement « node » est branché (parent vide : retire le lien).
  Future<void> setUplink(String node, String parent) =>
      _call('PUT', '/api/map/uplink', payload: {'node': node, 'parent': parent});

  /// La pile d'agents (maître et secours) ; null si l'agent est trop ancien.
  Future<StackInfo?> stack() async {
    try {
      final j = await _call('GET', '/api/stack') as Map<String, dynamic>?;
      return j == null ? null : StackInfo.fromJson(j);
    } on VigixException catch (e) {
      if (e.unreachable) rethrow;
      return null;
    }
  }

  /// Versions des agents et dernière version publiée ; null si l'agent est trop ancien.
  /// [refresh] : l'agent redemande la dernière version publiée au lieu de sa mémoire
  /// (30 min), au plus une fois par minute.
  Future<AgentUpdates?> updates({bool refresh = false}) async {
    try {
      final j = await _call('GET', refresh ? '/api/update?refresh=1' : '/api/update') as Map<String, dynamic>?;
      return j == null ? null : AgentUpdates.fromJson(j);
    } on VigixException catch (e) {
      if (e.unreachable) rethrow;
      return null;
    }
  }

  /// Met la pile à jour : les secours un par un, le maître en dernier.
  Future<void> startUpdate() => _call('POST', '/api/update');

  /// Le maître cède sa place (10 minutes) : pour tester la relève.
  Future<void> switchover() => _call('POST', '/api/stack/switchover');

  Future<void> setPriority(String id, int priority) =>
      _call('PUT', '/api/stack/priority', payload: {'id': id, 'priority': priority});

  /// Offre en vigueur sur ce site ; null si l'agent est trop ancien.
  Future<SiteLicense?> license() async {
    try {
      final j = await _call('GET', '/api/license') as Map<String, dynamic>?;
      return j == null ? null : SiteLicense.fromJson(j);
    } on VigixException catch (e) {
      if (e.unreachable) rethrow;
      return null;
    }
  }

  /// Transmet une licence signée au site (vérifiée par l'agent), avec au besoin
  /// la clé qui lui permet de la renouveler seul (refresh_url, refresh_key).
  Future<void> putLicense(Map<String, String> body) => _call('PUT', '/api/license', payload: body);

  Future<void> accept(String id) => _call('POST', '/api/agents/$id/accept');

  Future<void> remove(String id) => _call('DELETE', '/api/agents/$id');
}
