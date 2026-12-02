import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

import '../api.dart';
import '../models.dart';

/// Adresse du serveur de comptes, fixée à la compilation (--dart-define=VIGIX_ACCOUNTS_URL=…).
/// Vide : les comptes ne sont pas encore disponibles dans cette version.
const accountsUrl = String.fromEnvironment('VIGIX_ACCOUNTS_URL');

/// Requête HTTP vers le serveur de comptes : (statut, corps).
typedef AccountTransport = Future<(int, String)> Function(String method, String url, {String? token, Object? body});

Future<(int, String)> _httpTransport(String method, String url, {String? token, Object? body}) async {
  final client = HttpClient()..connectionTimeout = const Duration(seconds: 10);
  try {
    final req = await client.openUrl(method, Uri.parse(url));
    req.headers.contentType = ContentType.json;
    if (token != null) req.headers.set(HttpHeaders.authorizationHeader, 'Bearer $token');
    if (body != null) req.write(jsonEncode(body));
    final resp = await req.close().timeout(const Duration(seconds: 20));
    return (resp.statusCode, await resp.transform(utf8.decoder).join());
  } finally {
    client.close();
  }
}

class AccountException implements Exception {
  final String message;
  AccountException(this.message);
  @override
  String toString() => message;
}

/// Offre telle que délivrée par le serveur de comptes.
class AccountLicense {
  final String token; // licence signée, transmise aux agents
  final String email;
  final String plan;
  final List<String> features;
  final int maxHosts;
  final DateTime expires;
  final DateTime issued;

  AccountLicense({
    required this.token,
    required this.email,
    required this.plan,
    required this.features,
    required this.maxHosts,
    required this.expires,
    required this.issued,
  });

  factory AccountLicense.fromJson(Map<String, dynamic> j) => AccountLicense(
    token: j['license'] as String? ?? '',
    email: j['email'] as String? ?? '',
    plan: j['plan'] as String? ?? 'free',
    features: [for (final f in j['features'] as List<dynamic>? ?? []) '$f'],
    maxHosts: (j['max_hosts'] as num?)?.toInt() ?? 0,
    expires: DateTime.fromMillisecondsSinceEpoch(((j['expires'] as num?)?.toInt() ?? 0) * 1000),
    issued: DateTime.fromMillisecondsSinceEpoch(((j['issued'] as num?)?.toInt() ?? 0) * 1000),
  );

  Map<String, dynamic> toJson() => {
    'license': token,
    'email': email,
    'plan': plan,
    'features': features,
    'max_hosts': maxHosts,
    'expires': expires.millisecondsSinceEpoch ~/ 1000,
    'issued': issued.millisecondsSinceEpoch ~/ 1000,
  };
}

/// Nom affiché d'une offre.
String planName(String plan) => switch (plan) {
  'network' => 'Network',
  'protect' => 'Protect',
  'complete' => 'Complète',
  _ => 'Gratuite',
};

/// Résultat d'une demande de code : en mode test (pas encore d'envoi d'e-mails),
/// le serveur renvoie le code directement.
class CodeRequest {
  final bool sent;
  final String? testCode;
  CodeRequest(this.sent, this.testCode);
}

/// Compte Vigix de l'appli : connexion par code e-mail, licence, transmission aux sites.
class AccountService extends ChangeNotifier {
  static const _key = 'vigix.account';
  final FlutterSecureStorage _storage;
  final AccountTransport _send;
  final String baseUrl;

  AccountService({FlutterSecureStorage? storage, AccountTransport? transport, String? baseUrl})
    : _storage = storage ?? const FlutterSecureStorage(),
      _send = transport ?? _httpTransport,
      baseUrl = baseUrl ?? accountsUrl;

  bool get available => baseUrl.isNotEmpty;

  String? _token; // session (30 jours)
  String? email;
  AccountLicense? license;
  bool loaded = false;

  bool get signedIn => _token != null;

  Future<void> load() async {
    try {
      final raw = await _storage.read(key: _key);
      if (raw != null) {
        final j = jsonDecode(raw) as Map<String, dynamic>;
        _token = j['token'] as String?;
        email = j['email'] as String?;
        final l = j['license'] as Map<String, dynamic>?;
        license = l == null ? null : AccountLicense.fromJson(l);
      }
    } catch (_) {
      // stockage illisible : non connecté
    }
    loaded = true;
    notifyListeners();
  }

  Future<void> _save() async {
    if (_token == null) {
      await _storage.delete(key: _key);
    } else {
      await _storage.write(
        key: _key,
        value: jsonEncode({'token': _token, 'email': email, 'license': license?.toJson()}),
      );
    }
    notifyListeners();
  }

  Future<Map<String, dynamic>> _call(String method, String path, {Object? body, bool auth = false}) async {
    if (!available) throw AccountException("Les comptes ne sont pas encore disponibles dans cette version.");
    final (int status, String text) resp;
    try {
      resp = await _send(method, '$baseUrl$path', token: auth ? _token : null, body: body);
    } catch (_) {
      throw AccountException('Serveur de comptes injoignable. Vérifie ta connexion.');
    }
    Map<String, dynamic> j;
    try {
      j = jsonDecode(resp.$2) as Map<String, dynamic>;
    } catch (_) {
      j = {};
    }
    if (resp.$1 == 401 && auth) {
      _token = null;
      await _save();
    }
    if (resp.$1 >= 400) throw AccountException(j['error'] as String? ?? 'Erreur ${resp.$1}.');
    return j;
  }

  /// Demande un code de connexion pour cette adresse.
  Future<CodeRequest> requestCode(String address) async {
    final j = await _call('POST', '/v1/auth/start', body: {'email': address.trim()});
    return CodeRequest(j['sent'] == true, j['test_code'] as String?);
  }

  /// Valide le code reçu et ouvre la session, puis récupère la licence.
  Future<void> verify(String address, String code) async {
    final j = await _call('POST', '/v1/auth/verify', body: {'email': address.trim(), 'code': code.trim()});
    _token = j['token'] as String;
    email = j['email'] as String?;
    await _save();
    await refresh();
  }

  /// Récupère une licence à jour (30 jours).
  Future<AccountLicense> refresh() async {
    final l = AccountLicense.fromJson(await _call('GET', '/v1/license', auth: true));
    license = l;
    email = l.email;
    await _save();
    return l;
  }

  /// Renouvelle la licence si elle a plus d'un jour, puis la transmet aux sites.
  /// Silencieux : appelé à l'ouverture de l'appli.
  Future<void> renewAndPush(List<Site> sites) async {
    if (!available || !signedIn) return;
    try {
      final l = license;
      if (l == null || DateTime.now().difference(l.issued) > const Duration(days: 1)) await refresh();
      await pushTo(sites);
    } catch (_) {
      // hors ligne : les agents gardent leur licence (14 jours de grâce après l'échéance)
    }
  }

  /// Transmet la licence aux sites ; renvoie les erreurs par nom de site.
  Future<Map<String, String>> pushTo(List<Site> sites) async {
    final l = license;
    final errors = <String, String>{};
    if (l == null || l.token.isEmpty) return errors;
    for (final s in sites.where((s) => !s.demo)) {
      try {
        await VigixApi(s).putLicense(l.token);
      } catch (e) {
        errors[s.name] = '$e';
      }
    }
    return errors;
  }

  /// Ferme la session de l'appli. Les agents gardent leur licence jusqu'à son échéance.
  Future<void> signOut() async {
    try {
      if (signedIn) await _call('POST', '/v1/auth/logout', auth: true);
    } catch (_) {}
    _token = null;
    email = null;
    license = null;
    await _save();
  }
}
