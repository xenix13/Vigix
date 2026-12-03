import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

import '../api.dart';
import '../models.dart';
import '../store.dart';
import 'sync.dart';
import 'vault_crypto.dart';

/// Adresse du serveur de comptes, fixée à la compilation (--dart-define=VIGIX_ACCOUNTS_URL=…).
/// Vide : les comptes ne sont pas encore disponibles dans cette version.
const accountsUrl = String.fromEnvironment('VIGIX_ACCOUNTS_URL');

/// Itérations PBKDF2 pour un nouveau compte (environ une seconde sur un téléphone récent).
const defaultKdfIterations = 300000;

/// Longueur minimale d'un mot de passe.
const minPasswordLength = 10;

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
  final int status;
  AccountException(this.message, [this.status = 0]);
  @override
  String toString() => message;
}

/// Nom affiché d'une offre.
String planName(String plan) => switch (plan) {
  'network' => 'Network',
  'protect' => 'Protect',
  'complete' => 'Complète',
  _ => 'Gratuite',
};

/// Offre proposée à l'achat (GET /v1/plans).
class PlanOffer {
  final String plan;
  final num priceEur;
  final int periodDays;
  final bool available;

  const PlanOffer({required this.plan, required this.priceEur, this.periodDays = 31, this.available = true});

  factory PlanOffer.fromJson(Map<String, dynamic> j) => PlanOffer(
    plan: j['plan'] as String? ?? '',
    priceEur: j['price_eur'] as num? ?? 0,
    periodDays: (j['period_days'] as num?)?.toInt() ?? 31,
    available: j['available'] == true,
  );

  String get price => '${priceEur == priceEur.roundToDouble() ? priceEur.toInt() : priceEur} €';

  String get description => switch (plan) {
    'network' => 'Carte du réseau avec les flux, journaux, globe, pile d\'agents, hôtes illimités.',
    'protect' => 'Sécurité du réseau (nouvel appareil, usurpation, DHCP, DNS), pile d\'agents, hôtes illimités.',
    _ => 'Tout Network et Protect réunis.',
  };
}

/// Abonnement du compte : essai, actif (renouvelé), résilié (jusqu'à la fin de la période) ou gratuit.
class Subscription {
  final String plan;
  final String status; // trial | active | canceled | free
  final DateTime? periodEnd;
  final bool billing; // payé par carte (Stripe) : « Gérer le paiement » disponible

  const Subscription({this.plan = 'free', this.status = 'free', this.periodEnd, this.billing = false});

  factory Subscription.fromJson(Map<String, dynamic> j) {
    final end = (j['period_end'] as num?)?.toInt() ?? 0;
    return Subscription(
      plan: j['plan'] as String? ?? 'free',
      status: j['status'] as String? ?? 'free',
      periodEnd: end > 0 ? DateTime.fromMillisecondsSinceEpoch(end * 1000) : null,
      billing: j['billing'] == true,
    );
  }

  Map<String, dynamic> toJson() => {
    'plan': plan,
    'status': status,
    'period_end': (periodEnd?.millisecondsSinceEpoch ?? 0) ~/ 1000,
    'billing': billing,
  };

  String get _key => '$plan|$status|${periodEnd?.millisecondsSinceEpoch}';

  bool get trial => status == 'trial';

  /// Jours restants (arrondis au supérieur).
  int daysLeft([DateTime? now]) {
    final end = periodEnd;
    if (end == null) return 0;
    final h = end.difference(now ?? DateTime.now()).inHours;
    return h <= 0 ? 0 : (h + 23) ~/ 24;
  }
}

/// Résultat d'une demande de code de réinitialisation : en mode test (pas encore
/// d'envoi d'e-mails), le serveur renvoie le code directement.
class CodeRequest {
  final bool sent;
  final String? testCode;
  CodeRequest(this.sent, this.testCode);
}

/// Réinitialisation en cours : jeton, et clé du coffre si le serveur a pu la rendre.
class ResetTicket {
  final String token;
  final List<int>? vaultKey;
  ResetTicket(this.token, this.vaultKey);
  bool get keepsSites => vaultKey != null;
}

/// Compte Vigix de l'appli : connexion par mot de passe, sites synchronisés et
/// chiffrés de bout en bout, abonnement, licence transmise aux sites.
class AccountService extends ChangeNotifier {
  static const _key = 'vigix.account';
  final FlutterSecureStorage _storage;
  final AccountTransport _send;
  final String baseUrl;
  final SiteStore? store; // sites à synchroniser ; absent dans certains tests

  AccountService({FlutterSecureStorage? storage, AccountTransport? transport, String? baseUrl, this.store})
    : _storage = storage ?? const FlutterSecureStorage(),
      _send = transport ?? _httpTransport,
      baseUrl = baseUrl ?? accountsUrl;

  bool get available => baseUrl.isNotEmpty;

  String? _token; // session de l'appli
  String? _vaultKey; // clé du coffre (base64), gardée dans le stockage chiffré du système
  String? email;
  String? accountId;
  Subscription subscription = const Subscription();
  String? _license; // licence signée
  DateTime? _licenseIssued;
  DateTime? lastSync;
  bool loaded = false;

  bool get signedIn => _token != null && _vaultKey != null;

  Future<void> load() async {
    if (loaded) return;
    try {
      final raw = await _storage.read(key: _key);
      if (raw != null) {
        final j = jsonDecode(raw) as Map<String, dynamic>;
        _token = j['token'] as String?;
        _vaultKey = j['vault_key'] as String?;
        email = j['email'] as String?;
        accountId = j['account_id'] as String?;
        _license = j['license'] as String?;
        final li = (j['license_issued'] as num?)?.toInt();
        _licenseIssued = li == null ? null : DateTime.fromMillisecondsSinceEpoch(li * 1000);
        final sub = j['subscription'] as Map<String, dynamic>?;
        if (sub != null) subscription = Subscription.fromJson(sub);
        final ls = (j['last_sync'] as num?)?.toInt();
        lastSync = ls == null ? null : DateTime.fromMillisecondsSinceEpoch(ls);
      }
    } catch (_) {
      // stockage illisible : non connecté
    }
    loaded = true;
    store?.addListener(_onStore);
    _lastRevision = store?.syncRevision ?? 0;
    notifyListeners();
  }

  Future<void> _save() async {
    if (_token == null) {
      await _storage.delete(key: _key);
    } else {
      await _storage.write(
        key: _key,
        value: jsonEncode({
          'token': _token,
          'vault_key': _vaultKey,
          'email': email,
          'account_id': accountId,
          'license': _license,
          'license_issued': (_licenseIssued?.millisecondsSinceEpoch ?? 0) ~/ 1000,
          'subscription': subscription.toJson(),
          'last_sync': lastSync?.millisecondsSinceEpoch,
        }),
      );
    }
    notifyListeners();
  }

  Future<Map<String, dynamic>> _call(String method, String path, {Object? body, bool auth = false}) async {
    if (!available) throw AccountException('Les comptes ne sont pas encore disponibles dans cette version.');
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
    if (resp.$1 >= 400) throw AccountException(j['error'] as String? ?? 'Erreur ${resp.$1}.', resp.$1);
    return j;
  }

  static String? checkPassword(String password) =>
      password.length < minPasswordLength ? 'Le mot de passe doit faire au moins $minPasswordLength caractères.' : null;

  /// Crée le compte (essai de 15 jours) ; les sites déjà présents dans l'appli y sont envoyés.
  Future<void> register(String address, String password) async {
    final e = address.trim().toLowerCase();
    final bad = checkPassword(password);
    if (bad != null) throw AccountException(bad);
    final keys = await deriveKeys(e, password, defaultKdfIterations);
    final vaultKey = randomKey();
    final j = await _call(
      'POST',
      '/v1/auth/register',
      body: {
        'email': e,
        'auth_hash': keys.authHash,
        'wrapped_key': await sealBytes(keys.encKey, vaultKey),
        'kdf_iter': defaultKdfIterations,
        'vault_key': base64.encode(vaultKey), // copie de récupération, gardée chiffrée par le serveur
      },
    );
    await _signedIn(j, base64.encode(vaultKey));
  }

  /// Connexion : retrouve les sites enregistrés sur le compte.
  Future<void> login(String address, String password) async {
    final e = address.trim().toLowerCase();
    final pre = await _call('POST', '/v1/auth/prelogin', body: {'email': e});
    final keys = await deriveKeys(e, password, (pre['kdf_iter'] as num).toInt());
    final j = await _call('POST', '/v1/auth/login', body: {'email': e, 'auth_hash': keys.authHash});
    final Uint8List vaultKey;
    try {
      vaultKey = await openBytes(keys.encKey, j['wrapped_key'] as String);
    } catch (_) {
      throw AccountException('Coffre illisible avec ce mot de passe.');
    }
    await _signedIn(j, base64.encode(vaultKey));
  }

  Future<void> _signedIn(Map<String, dynamic> j, String vaultKey) async {
    _token = j['token'] as String;
    email = j['email'] as String?;
    _vaultKey = vaultKey;
    _license = null;
    _licenseIssued = null;
    await _save();
    if (j['escrow'] == false) {
      // Compte sans copie de récupération : on l'ajoute, pour garder les sites si le mot de passe est oublié.
      try {
        await _call('POST', '/v1/vault/escrow', auth: true, body: {'vault_key': vaultKey});
      } catch (_) {}
    }
    await sync();
    await refresh();
    await pushTo(store?.sites ?? const []);
  }

  /// Change le mot de passe : les sites synchronisés sont conservés.
  Future<void> changePassword(String oldPassword, String newPassword) async {
    final bad = checkPassword(newPassword);
    if (bad != null) throw AccountException(bad);
    final e = email!;
    final pre = await _call('POST', '/v1/auth/prelogin', body: {'email': e});
    final old = await deriveKeys(e, oldPassword, (pre['kdf_iter'] as num).toInt());
    final next = await deriveKeys(e, newPassword, defaultKdfIterations);
    await _call(
      'POST',
      '/v1/auth/password',
      auth: true,
      body: {
        'old_auth_hash': old.authHash,
        'auth_hash': next.authHash,
        'wrapped_key': await sealBytes(next.encKey, base64.decode(_vaultKey!)),
        'kdf_iter': defaultKdfIterations,
      },
    );
  }

  /// Mot de passe oublié, étape 1 : code envoyé par e-mail.
  Future<CodeRequest> requestReset(String address) async {
    final j = await _call('POST', '/v1/auth/reset/start', body: {'email': address.trim().toLowerCase()});
    return CodeRequest(j['sent'] == true, j['test_code'] as String?);
  }

  /// Mot de passe oublié, étape 2 : le code reçu. Indique si les sites seront conservés.
  Future<ResetTicket> verifyReset(String address, String code) async {
    final j = await _call(
      'POST',
      '/v1/auth/reset/verify',
      body: {'email': address.trim().toLowerCase(), 'code': code.trim()},
    );
    final vk = j['vault_key'] as String?;
    return ResetTicket(j['reset_token'] as String, vk == null ? null : base64.decode(base64.normalize(vk)));
  }

  /// Mot de passe oublié, étape 3 : nouveau mot de passe. Si le serveur a rendu
  /// la clé du coffre, elle est rechiffrée et les sites restent ; sinon le coffre
  /// repart de zéro et les sites de cette appli y sont renvoyés.
  Future<bool> finishReset(String address, ResetTicket ticket, String newPassword) async {
    final bad = checkPassword(newPassword);
    if (bad != null) throw AccountException(bad);
    final e = address.trim().toLowerCase();
    final keys = await deriveKeys(e, newPassword, defaultKdfIterations);
    final vaultKey = ticket.vaultKey ?? randomKey();
    final j = await _call(
      'POST',
      '/v1/auth/reset/finish',
      body: {
        'reset_token': ticket.token,
        'keep': ticket.vaultKey != null,
        'auth_hash': keys.authHash,
        'wrapped_key': await sealBytes(keys.encKey, vaultKey),
        'kdf_iter': defaultKdfIterations,
      },
    );
    await _signedIn(j, base64.encode(vaultKey));
    return j['kept'] == true;
  }

  // --- Synchronisation des sites ---

  int _lastRevision = 0;
  Timer? _debounce;
  Future<void>? _syncing;

  void _onStore() {
    final rev = store?.syncRevision ?? 0;
    if (rev == _lastRevision || !signedIn) return;
    _lastRevision = rev;
    _debounce?.cancel();
    _debounce = Timer(const Duration(seconds: 2), () => sync().catchError((_) {}));
  }

  /// Fusionne les sites de l'appli avec ceux du compte, dans les deux sens.
  Future<void> sync() => _syncing ??= _doSync().whenComplete(() => _syncing = null);

  Future<void> _doSync() async {
    final st = store;
    if (st == null || !signedIn) return;
    final key = base64.decode(_vaultKey!);
    var v = await _call('GET', '/v1/vault', auth: true);
    for (var attempt = 0; attempt < 4; attempt++) {
      final data = v['data'] as String? ?? '';
      SyncData remote;
      try {
        remote = data.isEmpty ? SyncData() : SyncData.fromJson(await openJson(key, data));
      } catch (_) {
        throw AccountException('Coffre illisible : reconnecte-toi.');
      }
      final merged = mergeSync(st.syncData(), remote);
      await st.applySync(merged);
      _lastRevision = st.syncRevision;
      if (jsonEncode(merged.toJson()) == jsonEncode(remote.toJson())) break;
      try {
        await _call(
          'PUT',
          '/v1/vault',
          auth: true,
          body: {'base_version': v['version'], 'data': await sealJson(key, merged.toJson())},
        );
        break;
      } on AccountException catch (e) {
        if (e.status != 409) rethrow;
        v = await _call('GET', '/v1/vault', auth: true); // écrit ailleurs entre-temps : on refusionne
      }
    }
    lastSync = DateTime.now();
    await _save();
  }

  // --- Abonnement et licence ---

  Future<Subscription> refreshSubscription() async {
    subscription = Subscription.fromJson(await _call('GET', '/v1/subscription', auth: true));
    await _save();
    return subscription;
  }

  /// Résilie : l'offre reste active jusqu'à la fin de la période payée, puis passe en gratuit.
  Future<void> cancel() async {
    subscription = Subscription.fromJson(await _call('POST', '/v1/subscription/cancel', auth: true));
    await refresh();
  }

  Future<void> resume() async {
    subscription = Subscription.fromJson(await _call('POST', '/v1/subscription/resume', auth: true));
    await refresh();
  }

  /// Offres en vente ; vide si le paiement en ligne n'est pas encore ouvert.
  Future<List<PlanOffer>> plans() async {
    final j = await _call('GET', '/v1/plans');
    if (j['payment'] != true) return const [];
    return [
      for (final p in j['plans'] as List<dynamic>? ?? [])
        if (PlanOffer.fromJson(p as Map<String, dynamic>) case final o when o.available) o,
    ];
  }

  /// Page de paiement Stripe pour cette offre (à ouvrir dans le navigateur).
  Future<String> checkoutUrl(String plan) async =>
      (await _call('POST', '/v1/billing/checkout', auth: true, body: {'plan': plan}))['url'] as String;

  /// Espace Stripe : carte, factures, changement d'offre.
  Future<String> portalUrl() async =>
      (await _call('POST', '/v1/billing/portal', auth: true, body: {}))['url'] as String;

  /// Retour du navigateur après un paiement : Stripe prévient le serveur en
  /// quelques secondes. Dès que l'abonnement a changé, la nouvelle licence part
  /// vers les sites. Renvoie vrai si quelque chose a changé.
  Future<bool> afterPayment({int tries = 6, Duration every = const Duration(seconds: 3)}) async {
    final before = subscription._key;
    for (var i = 0; i < tries; i++) {
      if (i > 0) await Future<void>.delayed(every);
      await refresh();
      if (subscription._key != before) {
        await pushTo(store?.sites ?? const []);
        return true;
      }
    }
    return false;
  }

  /// Licence à jour et état de l'abonnement.
  Future<void> refresh() async {
    final j = await _call('GET', '/v1/license', auth: true);
    _license = j['license'] as String?;
    _licenseIssued = DateTime.fromMillisecondsSinceEpoch(((j['issued'] as num?)?.toInt() ?? 0) * 1000);
    accountId = j['account_id'] as String?;
    await refreshSubscription();
  }

  /// Transmet la licence aux sites. La première fois, chaque site reçoit aussi
  /// une clé qui permet à son agent de renouveler seul sa licence chaque jour.
  /// Renvoie les erreurs par nom de site.
  Future<Map<String, String>> pushTo(List<Site> sites) async {
    final lic = _license;
    final errors = <String, String>{};
    if (lic == null || accountId == null) return errors;
    for (final s in sites.where((s) => !s.demo)) {
      try {
        final pref = 'sitekey.${s.id}';
        final body = <String, String>{'license': lic};
        final known = store?.globalPref(pref) == accountId;
        if (!known) {
          final k = await _call('POST', '/v1/sites/key', auth: true, body: {'label': s.name});
          body['refresh_url'] = baseUrl;
          body['refresh_key'] = k['key'] as String;
        }
        await VigixApi(s).putLicense(body);
        if (!known) await store?.setGlobalPref(pref, accountId!);
      } catch (e) {
        errors[s.name] = '$e';
      }
    }
    return errors;
  }

  /// À l'ouverture de l'appli : synchronise, renouvelle la licence (au plus une
  /// fois par jour) et la transmet. Silencieux hors ligne.
  Future<void> startup() async {
    await load();
    if (!available || !signedIn) return;
    try {
      await sync();
    } catch (_) {}
    try {
      final issued = _licenseIssued;
      if (_license == null || issued == null || DateTime.now().difference(issued) > const Duration(days: 1)) {
        await refresh();
        await pushTo(store?.sites ?? const []);
      }
    } catch (_) {}
  }

  /// Ferme la session de l'appli. Les sites restent dans l'appli et sur le compte.
  Future<void> signOut() async {
    try {
      if (_token != null) await _call('POST', '/v1/auth/logout', auth: true);
    } catch (_) {}
    _clear();
    await _save();
  }

  /// Supprime le compte, son coffre et son abonnement. Les sites restent dans l'appli.
  Future<void> deleteAccount(String password) async {
    final e = email!;
    final pre = await _call('POST', '/v1/auth/prelogin', body: {'email': e});
    final keys = await deriveKeys(e, password, (pre['kdf_iter'] as num).toInt());
    await _call('DELETE', '/v1/account', auth: true, body: {'auth_hash': keys.authHash});
    _clear();
    await _save();
  }

  void _clear() {
    _token = null;
    _vaultKey = null;
    email = null;
    accountId = null;
    _license = null;
    _licenseIssued = null;
    subscription = const Subscription();
    lastSync = null;
  }

  @override
  void dispose() {
    _debounce?.cancel();
    store?.removeListener(_onStore);
    super.dispose();
  }
}
