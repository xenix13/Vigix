import 'dart:convert';

import 'package:flutter/foundation.dart';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';

import 'models.dart';

/// Sites enregistrés (jetons compris), dans le stockage chiffré du système :
/// Keychain sur iOS / macOS, Keystore sur Android, Credential Manager sous
/// Windows, libsecret sous Linux.
class SiteStore extends ChangeNotifier {
  static const _key = 'vigix.sites';
  static const _currentKey = 'vigix.current';
  static const _prefsKey = 'vigix.prefs';
  final FlutterSecureStorage _storage;

  SiteStore([FlutterSecureStorage? storage]) : _storage = storage ?? const FlutterSecureStorage();

  List<Site> _sites = [];

  /// Préférences d'affichage par site : éléments épinglés, sections masquées.
  Map<String, dynamic> _prefs = {};
  String? _currentId;
  bool loaded = false;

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
      final p = await _storage.read(key: _prefsKey);
      if (p != null) _prefs = jsonDecode(p) as Map<String, dynamic>;
    } catch (_) {
      _sites = []; // stockage indisponible ou illisible : on repart de zéro
    }
    loaded = true;
    notifyListeners();
  }

  Future<void> _save() async {
    await _storage.write(key: _key, value: jsonEncode(_sites.map((s) => s.toJson()).toList()));
    if (_currentId != null) await _storage.write(key: _currentKey, value: _currentId);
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
    _sites.removeWhere((s) => s.url == site.url && !s.demo); // ré-appairage : remplace l'ancien
    _sites.add(site);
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
    notifyListeners();
    await _save();
  }

  Future<void> setAltUrls(Site site, List<String> urls) async {
    final i = _sites.indexWhere((s) => s.id == site.id);
    if (i < 0) return;
    _sites[i] = _sites[i].copyWith(altUrls: urls);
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
    notifyListeners();
    await _save();
  }

  Future<void> remove(Site site) async {
    _sites.removeWhere((s) => s.id == site.id);
    if (_currentId == site.id) _currentId = _sites.isEmpty ? null : _sites.first.id;
    notifyListeners();
    await _save();
  }
}
