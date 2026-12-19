import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';

import '../models.dart';
import 'crypto.dart';

/// Écoute en continu les canaux de notifications des sites (flux JSON de ntfy)
/// et transmet chaque alerte déchiffrée. Reconnexion automatique ; reprise
/// au dernier message reçu (« since »), sans doublon ni perte après une coupure.
class PushListener {
  final Future<List<Site>> Function() loadSites;
  final void Function(Site site, Map<String, dynamic> message) onMessage;
  final Future<String?> Function() loadSince;
  final Future<void> Function(String id) saveSince;
  final Future<Map<String, dynamic>?> Function(String key, String sealed) open;

  PushListener({
    required this.loadSites,
    required this.onMessage,
    required this.loadSince,
    required this.saveSince,
    this.open = openSealed,
  });

  // Chaque démarrage a son numéro : une boucle d'un démarrage précédent s'arrête d'elle-même
  // (sinon chaque relance en ajoutait une, et chaque alerte arrivait autant de fois).
  int _gen = 0;
  bool _running = false;
  String _key = '';
  final _clients = <HttpClient>[];

  // Messages déjà transmis (identifiants ntfy) : jamais deux fois la même alerte,
  // même si ntfy la renvoie après une reconnexion.
  final _seen = <String>{};
  final _seenOrder = <String>[];

  /// Nombre de boucles d'écoute en cours (tests).
  @visibleForTesting
  int loops = 0;

  bool _alive(int gen) => _running && gen == _gen;

  Future<void> start() async {
    final gen = ++_gen;
    _running = true;
    final sites = (await loadSites()).where((s) => s.hasPush && !s.demo).toList();
    if (!_alive(gen)) return;
    _key = _keyOf(sites);
    final byServer = <String, List<Site>>{};
    for (final s in sites) {
      byServer.putIfAbsent(s.pushServer.isEmpty ? 'https://ntfy.sh' : s.pushServer, () => []).add(s);
    }
    for (final e in byServer.entries) {
      unawaited(_listen(e.key, e.value, gen));
    }
  }

  static String _keyOf(List<Site> sites) =>
      (sites.map((s) => '${s.pushServer}|${s.pushTopic}|${s.pushKey}').toList()..sort()).join(',');

  void stop() {
    _running = false;
    _gen++;
    for (final c in _clients) {
      c.close(force: true);
    }
    _clients.clear();
  }

  /// Recharge la liste des sites (site ajouté ou retiré dans l'appli) ; ne coupe rien
  /// si elle n'a pas changé.
  Future<void> restart() async {
    if (_running) {
      final sites = (await loadSites()).where((s) => s.hasPush && !s.demo).toList();
      if (_running && _keyOf(sites) == _key) return;
    }
    stop();
    await start();
  }

  bool _firstTime(String? id) {
    if (id == null) return true;
    if (!_seen.add(id)) return false;
    _seenOrder.add(id);
    if (_seenOrder.length > 500) _seen.remove(_seenOrder.removeAt(0));
    return true;
  }

  Future<void> _listen(String server, List<Site> sites, int gen) async {
    final byTopic = {for (final s in sites) s.pushTopic: s};
    var backoff = const Duration(seconds: 5);
    loops++;
    try {
      await _loop(server, byTopic, gen, backoff);
    } finally {
      loops--;
    }
  }

  Future<void> _loop(String server, Map<String, Site> byTopic, int gen, Duration backoff) async {
    while (_alive(gen)) {
      final client = HttpClient()..idleTimeout = const Duration(seconds: 100);
      _clients.add(client);
      try {
        final since = await loadSince() ?? '10m';
        final url = Uri.parse('$server/${byTopic.keys.join(',')}/json?since=${Uri.encodeQueryComponent(since)}');
        final resp = await (await client.getUrl(url)).close();
        if (resp.statusCode != 200) throw HttpException('HTTP ${resp.statusCode}');
        backoff = const Duration(seconds: 5);
        // ntfy envoie un « keepalive » toutes les ~45 s : sans rien pendant 2 min, on se reconnecte.
        final lines = resp.transform(utf8.decoder).transform(const LineSplitter()).timeout(const Duration(minutes: 2));
        await for (final line in lines) {
          if (!_alive(gen)) break;
          final ev = jsonDecode(line) as Map<String, dynamic>;
          if (ev['event'] != 'message') continue;
          final site = byTopic[ev['topic']];
          if (site == null) continue;
          final id = ev['id'] as String?;
          if (!_firstTime(id)) continue;
          final msg = await open(site.pushKey, ev['message'] as String? ?? '');
          if (msg != null && _alive(gen)) onMessage(site, msg);
          if (id != null) await saveSince(id);
        }
      } catch (_) {
        // coupure réseau, téléphone en veille, serveur indisponible : on réessaie
      } finally {
        client.close(force: true);
        _clients.remove(client);
      }
      if (!_alive(gen)) break;
      await Future<void>.delayed(backoff);
      backoff = Duration(seconds: (backoff.inSeconds * 2).clamp(5, 60));
    }
  }
}
