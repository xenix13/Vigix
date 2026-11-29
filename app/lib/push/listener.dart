import 'dart:async';
import 'dart:convert';
import 'dart:io';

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

  PushListener({required this.loadSites, required this.onMessage, required this.loadSince, required this.saveSince});

  bool _stopped = false;
  final _clients = <HttpClient>[];

  Future<void> start() async {
    _stopped = false;
    final sites = (await loadSites()).where((s) => s.hasPush && !s.demo).toList();
    final byServer = <String, List<Site>>{};
    for (final s in sites) {
      byServer.putIfAbsent(s.pushServer.isEmpty ? 'https://ntfy.sh' : s.pushServer, () => []).add(s);
    }
    for (final e in byServer.entries) {
      unawaited(_listen(e.key, e.value));
    }
  }

  void stop() {
    _stopped = true;
    for (final c in _clients) {
      c.close(force: true);
    }
    _clients.clear();
  }

  /// Recharge la liste des sites (site ajouté ou retiré dans l'appli).
  Future<void> restart() async {
    stop();
    await start();
  }

  Future<void> _listen(String server, List<Site> sites) async {
    final byTopic = {for (final s in sites) s.pushTopic: s};
    var backoff = const Duration(seconds: 5);
    while (!_stopped) {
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
          if (_stopped) break;
          final ev = jsonDecode(line) as Map<String, dynamic>;
          if (ev['event'] != 'message') continue;
          final site = byTopic[ev['topic']];
          if (site == null) continue;
          final msg = await openSealed(site.pushKey, ev['message'] as String? ?? '');
          if (msg != null) onMessage(site, msg);
          final id = ev['id'] as String?;
          if (id != null) await saveSince(id);
        }
      } catch (_) {
        // coupure réseau, téléphone en veille, serveur indisponible : on réessaie
      } finally {
        client.close(force: true);
        _clients.remove(client);
      }
      if (_stopped) break;
      await Future<void>.delayed(backoff);
      backoff = Duration(seconds: (backoff.inSeconds * 2).clamp(5, 60));
    }
  }
}
