import 'dart:convert';

import 'package:flutter/foundation.dart';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';

import 'account/sync.dart';
import 'i18n.dart';
import 'models.dart';

/// Sites enregistrés (jetons compris), dans le stockage chiffré du système :
/// Keychain sur iOS / macOS, Keystore sur Android, Credential Manager sous
/// Windows, libsecret sous Linux.
class SiteStore extends ChangeNotifier {
  static const _key = 'vigix.sites';
  static const _currentKey = 'vigix.current';
  static const _prefsKey = 'vigix.prefs';
  static const _syncKey = 'vigix.sync';
  static const _langKey = 'vigix.lang';
  final FlutterSecureStorage _storage;

  SiteStore([FlutterSecureStorage? storage]) : _storage = storage ?? const FlutterSecureStorage();

  List<Site> _sites = [];

  /// Préférences d'affichage par site : éléments épinglés, sections masquées.
  Map<String, dynamic> _prefs = {};
  String? _currentId;
  bool loaded = false;

  /// Synchronisation avec le compte : date de dernière modification de chaque
  /// site et sites supprimés (pour ne pas les voir revenir depuis une autre appli).
  Map<String, int> _stamps = {};
  Map<String, int> _deleted = {};

  /// Augmente à chaque changement à synchroniser (ajout, renommage, suppression…).
  int syncRevision = 0;

  /// Langue choisie dans l'appli ; vide = celle du téléphone.
  String language = '';

  Future<void> setLanguage(String code) async {
    language = code;
    appLang.value = appLanguages.containsKey(code) ? code : systemLanguage();
    try {
      await _storage.write(key: _langKey, value: code);
    } catch (_) {
      // stockage indisponible : la langue vaut pour cette session
    }
    notifyListeners();
  }

  List<Site> get sites => List.unmodifiable(_sites);

  Site? get current {
    if (_sites.isEmpty) return null;
    return _sites.firstWhere((s) => s.id == _currentId, orElse: () => _sites.first);
  }

  Future<void> load() async {
    try {
      final raw = await _storage.read(key: _key);
      if (raw != null) {
        _sites = (jsonDecode(raw) as List<dynamic>).map((e) => Site.fromJson(e as Map<String, dynamic>)).toList();
      }
      _currentId = await _storage.read(key: _currentKey);
      language = await _storage.read(key: _langKey) ?? '';
      appLang.value = appLanguages.containsKey(language) ? language : systemLanguage();
      final p = await _storage.read(key: _prefsKey);
      if (p != null) _prefs = jsonDecode(p) as Map<String, dynamic>;
      final sy = await _storage.read(key: _syncKey);
      if (sy != null) {
        final j = jsonDecode(sy) as Map<String, dynamic>;
        _stamps = (j['stamps'] as Map<String, dynamic>? ?? {}).map((k, v) => MapEntry(k, (v as num).toInt()));
        _deleted = (j['deleted'] as Map<String, dynamic>? ?? {}).map((k, v) => MapEntry(k, (v as num).toInt()));
      }
    } catch (_) {
      _sites = []; // stockage indisponible ou illisible : on repart de zéro
    }
    loaded = true;
    notifyListeners();
  }

  Future<void> _save() async {
    await _storage.write(key: _key, value: jsonEncode(_sites.map((s) => s.toJson()).toList()));
    if (_currentId != null) await _storage.write(key: _currentKey, value: _currentId);
    await _storage.write(key: _syncKey, value: jsonEncode({'stamps': _stamps, 'deleted': _deleted}));
  }

  int get _now => DateTime.now().millisecondsSinceEpoch;

  void _touch(Site s) {
    if (s.demo) return;
    _stamps[s.id] = _now;
    _deleted.remove(s.id);
    syncRevision++;
  }

  void _forget(Site s) {
    if (s.demo) return;
    _stamps.remove(s.id);
    _deleted[s.id] = _now;
    syncRevision++;
  }

  /// État à synchroniser (le site de démonstration reste local).
  SyncData syncData() => SyncData(
    sites: {for (final s in _sites.where((s) => !s.demo)) s.id: s.toJson()},
    updated: {for (final s in _sites.where((s) => !s.demo)) s.id: _stamps[s.id] ?? 0},
    deleted: Map.of(_deleted),
  );

  /// Applique l'état fusionné avec le compte ; renvoie vrai si les sites ont changé.
  Future<bool> applySync(SyncData merged) async {
    final before = jsonEncode(syncData().toJson()['sites']);
    final incoming = {for (final s in merged.toSites()) s.id: s};
    final next = <Site>[
      for (final s in _sites)
        if (s.demo) s else if (incoming.containsKey(s.id)) incoming.remove(s.id)!,
      ...incoming.values,
    ];
    _sites = next;
    _stamps = Map.of(merged.updated);
    _deleted = Map.of(merged.deleted);
    if (_currentId != null && !_sites.any((s) => s.id == _currentId)) {
      _currentId = _sites.isEmpty ? null : _sites.first.id;
    }
    final changed = jsonEncode(syncData().toJson()['sites']) != before;
    if (changed) notifyListeners();
    await _save();
    return changed;
  }

  List<String> _list(String siteId, String name) =>
      ((_prefs[siteId] as Map?)?[name] as List?)?.cast<String>() ?? const [];

  Future<void> _setList(String siteId, String name, List<String> v) async {
    _prefs[siteId] = {...?(_prefs[siteId] as Map?), name: v};
    notifyListeners();
    await _storage.write(key: _prefsKey, value: jsonEncode(_prefs));
  }

  /// Réglage général de l'appli (hors site), conservé avec les préférences.
  String? globalPref(String name) => (_prefs['_appli'] as Map?)?[name] as String?;

  Future<void> setGlobalPref(String name, String value) async {
    _prefs['_appli'] = {...?(_prefs['_appli'] as Map?), name: value};
    await _storage.write(key: _prefsKey, value: jsonEncode(_prefs));
  }

  /// Éléments épinglés sur l'accueil (clés « module|élément »), dans l'ordre d'épinglage.
  List<String> pins(Site s) => _list(s.id, 'pins');

  Future<void> togglePin(Site s, String key) {
    final p = [...pins(s)];
    p.contains(key) ? p.remove(key) : p.add(key);
    return _setList(s.id, 'pins', p);
  }

  /// Sections de l'accueil masquées.
  Set<String> hidden(Site s) => _list(s.id, 'hidden').toSet();

  Future<void> toggleSection(Site s, String section) {
    final h = hidden(s);
    h.contains(section) ? h.remove(section) : h.add(section);
    return _setList(s.id, 'hidden', h.toList());
  }

  Future<void> add(Site site) async {
    for (final old in _sites.where((s) => s.url == site.url && !s.demo && s.id != site.id)) {
      _forget(old); // ré-appairage : remplace l'ancien
    }
    _sites.removeWhere((s) => s.url == site.url && !s.demo);
    _sites.add(site);
    _touch(site);
    _currentId = site.id;
    notifyListeners();
    await _save();
  }

  Future<void> select(Site site) async {
    _currentId = site.id;
    notifyListeners();
    await _save();
  }

  Future<void> rename(Site site, String name) async {
    final i = _sites.indexWhere((s) => s.id == site.id);
    if (i < 0) return;
    _sites[i] = site.copyWith(name: name);
    _touch(site);
    notifyListeners();
    await _save();
  }

  /// Le hub a changé d'adresse sur le réseau local : nouvelle adresse principale
  /// (synchronisée sur les autres appareils du compte).
  Future<void> relocate(Site site, String url) async {
    final i = _sites.indexWhere((s) => s.id == site.id);
    if (i < 0 || _sites[i].url == url) return;
    _sites[i] = _sites[i].copyWith(url: url);
    _touch(site);
    notifyListeners();
    await _save();
  }

  Future<void> setAltUrls(Site site, List<String> urls) async {
    final i = _sites.indexWhere((s) => s.id == site.id);
    if (i < 0) return;
    _sites[i] = _sites[i].copyWith(altUrls: urls);
    _touch(site);
    notifyListeners();
    await _save();
  }

  /// Le hub annonce son adresse publique : on la garde pour la liste des sites et,
  /// si l'utilisateur l'a demandé, l'adresse de secours qui passe par elle suit le changement.
  Future<void> learnPublicIp(Site site, String ip) async {
    final i = _sites.indexWhere((s) => s.id == site.id);
    if (i < 0 || ip.isEmpty || _sites[i].publicIp == ip) return;
    final cur = _sites[i];
    var alts = cur.altUrls;
    if (cur.followPublic) {
      final old = cur.publicIp.isEmpty ? null : cur.publicUrl(cur.publicIp);
      alts = {...alts.where((u) => u != old), cur.publicUrl(ip)}.toList();
    }
    _sites[i] = cur.copyWith(publicIp: ip, altUrls: alts);
    _touch(cur);
    notifyListeners();
    await _save();
  }

  /// Ajoute ou retire l'adresse publique des adresses de secours.
  Future<void> setFollowPublic(Site site, bool on) async {
    final i = _sites.indexWhere((s) => s.id == site.id);
    if (i < 0) return;
    final cur = _sites[i];
    final pub = cur.publicIp.isEmpty ? null : cur.publicUrl(cur.publicIp);
    final alts = [...cur.altUrls.where((u) => u != pub), if (on && pub != null) pub];
    _sites[i] = cur.copyWith(followPublic: on, altUrls: alts);
    _touch(cur);
    notifyListeners();
    await _save();
  }

  /// Mémorise les agents de la pile : si le maître tombe, l'appli bascule sur eux.
  Future<void> learnStack(Site site, StackInfo info) async {
    final i = _sites.indexWhere((s) => s.id == site.id);
    if (i < 0) return;
    final others = info.members.where((m) => m.url.isNotEmpty && m.fingerprint.isNotEmpty && m.url != site.url);
    final urls = others.map((m) => m.url).toList()..sort();
    final fps = others.map((m) => normalizeFingerprint(m.fingerprint)).toSet().toList()..sort();
    final cur = _sites[i];
    if (listEquals(urls, cur.stackUrls) && listEquals(fps, cur.stackFingerprints)) return;
    _sites[i] = cur.copyWith(stackUrls: urls, stackFingerprints: fps);
    _touch(cur);
    notifyListeners();
    await _save();
  }

  Future<void> remove(Site site) async {
    if (_sites.any((s) => s.id == site.id)) _forget(site);
    _sites.removeWhere((s) => s.id == site.id);
    if (_currentId == site.id) _currentId = _sites.isEmpty ? null : _sites.first.id;
    notifyListeners();
    await _save();
  }
}
