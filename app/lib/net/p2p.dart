import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:flutter_webrtc/flutter_webrtc.dart';

import '../models.dart';
import '../push/crypto.dart';

/// Accès distant au hub sans VPN ni port ouvert.
///
/// L'appli publie une demande de connexion chiffrée (clé du QR code) sur le
/// canal de notifications du site ; le hub répond de la même façon ; puis les
/// deux se connectent en direct (WebRTC, traversée de NAT par STUN). Les
/// requêtes passent ensuite par ce canal de données, chiffré de bout en bout.
class P2PTransport {
  static bool get supported => true;
  static final Map<String, Future<_Conn>> _conns = {};

  static const stun = ['stun:stun.l.google.com:19302', 'stun:stun.cloudflare.com:3478'];

  static bool isOpen(Site site) => _open[site.id]?.alive ?? false;
  static final Map<String, _Conn> _open = {};

  static Future<(int, String)> request(Site site, String method, String path, String? payload) async {
    var f = _conns[site.id];
    final current = _open[site.id];
    if (f == null || (current != null && !current.alive)) {
      f = _Conn.open(site);
      _conns[site.id] = f;
    }
    try {
      final c = await f;
      _open[site.id] = c;
      return await c.send(method, path, site.token, payload);
    } catch (_) {
      _conns.remove(site.id);
      _open.remove(site.id)?.close();
      rethrow;
    }
  }

  static void closeSite(Site site) {
    _conns.remove(site.id);
    _open.remove(site.id)?.close();
  }

  static void closeAll() {
    for (final c in _open.values) {
      c.close();
    }
    _open.clear();
    _conns.clear();
  }
}

class _Conn {
  final RTCPeerConnection pc;
  final RTCDataChannel dc;
  bool alive = true;
  int _next = 1;
  final Map<int, Completer<(int, String)>> _pending = {};
  final Map<int, StringBuffer> _parts = {};

  _Conn(this.pc, this.dc) {
    dc.messageStream.listen((m) {
      final r = jsonDecode(m.text) as Map<String, dynamic>;
      final id = r['id'] as int;
      final buf = _parts.putIfAbsent(id, StringBuffer.new)..write(r['b'] as String? ?? '');
      if (r['more'] == true) return;
      _parts.remove(id);
      _pending.remove(id)?.complete((r['s'] as int, buf.toString()));
    });
    pc.onConnectionState = (s) {
      if (s == RTCPeerConnectionState.RTCPeerConnectionStateFailed ||
          s == RTCPeerConnectionState.RTCPeerConnectionStateClosed ||
          s == RTCPeerConnectionState.RTCPeerConnectionStateDisconnected) {
        _fail();
      }
    };
    dc.onDataChannelState = (s) {
      if (s == RTCDataChannelState.RTCDataChannelClosed) _fail();
    };
  }

  void _fail() {
    alive = false;
    for (final c in _pending.values) {
      c.completeError(StateError('liaison directe coupée'));
    }
    _pending.clear();
  }

  void close() {
    _fail();
    dc.close();
    pc.close();
  }

  Future<(int, String)> send(String method, String path, String token, String? payload) {
    if (!alive) throw StateError('liaison directe coupée');
    final id = _next++;
    final c = Completer<(int, String)>();
    _pending[id] = c;
    dc.send(RTCDataChannelMessage(jsonEncode({'id': id, 'm': method, 'p': path, 'a': token, 'b': ?payload})));
    return c.future.timeout(
      const Duration(seconds: 20),
      onTimeout: () {
        _pending.remove(id);
        throw TimeoutException('le hub ne répond pas');
      },
    );
  }

  static String _sid() {
    final r = Random.secure();
    return List.generate(16, (_) => r.nextInt(256).toRadixString(16).padLeft(2, '0')).join();
  }

  static Future<_Conn> open(Site site) async {
    final server = (site.pushServer.isEmpty ? 'https://ntfy.sh' : site.pushServer).replaceAll(RegExp(r'/+$'), '');
    final pc = await createPeerConnection({
      'iceServers': [
        {'urls': P2PTransport.stun},
      ],
    });
    try {
      final dc = await pc.createDataChannel('api', RTCDataChannelInit()..ordered = true);
      final opened = Completer<void>();
      dc.onDataChannelState = (s) {
        if (s == RTCDataChannelState.RTCDataChannelOpen && !opened.isCompleted) opened.complete();
      };
      final gathered = Completer<void>();
      pc.onIceGatheringState = (s) {
        if (s == RTCIceGatheringState.RTCIceGatheringStateComplete && !gathered.isCompleted) gathered.complete();
      };
      await pc.setLocalDescription(await pc.createOffer({}));
      // Toutes les adresses candidates dans une seule demande (le hub ne fait pas d'échange au fil de l'eau).
      await gathered.future.timeout(const Duration(seconds: 5), onTimeout: () {});
      final local = await pc.getLocalDescription();
      if (local?.sdp == null) throw StateError('offre WebRTC vide');

      final sid = _sid();
      final since = DateTime.now().millisecondsSinceEpoch ~/ 1000 - 5;
      final answer = _waitAnswer(
        server,
        '${site.pushTopic}-a',
        site.pushKey,
        sid,
        since,
      ).timeout(const Duration(seconds: 25));
      answer.ignore(); // l'erreur éventuelle est relevée plus bas, au moment d'attendre
      final sealed = await sealMessage(site.pushKey, {
        'type': 'offer',
        'sid': sid,
        'sdp': local!.sdp,
        't': DateTime.now().millisecondsSinceEpoch ~/ 1000,
      });
      await Future<void>.delayed(const Duration(milliseconds: 300)); // abonnement en place avant l'envoi
      final http = HttpClient()..connectionTimeout = const Duration(seconds: 8);
      try {
        final req = await http.postUrl(Uri.parse('$server/${site.pushTopic}-h'));
        req.write(sealed);
        final resp = await req.close();
        await resp.drain<void>();
        if (resp.statusCode >= 300) throw HttpException('signalisation : HTTP ${resp.statusCode}');
      } finally {
        http.close();
      }
      final sdp = await answer;
      await pc.setRemoteDescription(RTCSessionDescription(sdp, 'answer'));
      await opened.future.timeout(const Duration(seconds: 15));
      return _Conn(pc, dc);
    } catch (_) {
      await pc.close();
      rethrow;
    }
  }

  /// Attend la réponse chiffrée du hub correspondant à cette demande.
  static Future<String> _waitAnswer(String server, String topic, String key, String sid, int since) async {
    final client = HttpClient()..connectionTimeout = const Duration(seconds: 8);
    try {
      final resp = await (await client.getUrl(Uri.parse('$server/$topic/json?since=$since'))).close();
      if (resp.statusCode != 200) throw HttpException('signalisation : HTTP ${resp.statusCode}');
      final lines = resp.transform(utf8.decoder).transform(const LineSplitter());
      await for (final line in lines.timeout(const Duration(seconds: 20))) {
        final ev = jsonDecode(line) as Map<String, dynamic>;
        if (ev['event'] != 'message') continue;
        final env = await openSealed(key, ev['message'] as String? ?? '');
        if (env != null && env['type'] == 'answer' && env['sid'] == sid) return env['sdp'] as String;
      }
      throw TimeoutException('le hub n\'a pas répondu');
    } finally {
      client.close(force: true);
    }
  }
}
