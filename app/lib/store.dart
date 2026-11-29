import 'dart:convert';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:material_ui/material_ui.dart';

import 'models.dart';

/// Sites enregistrés (jetons compris), dans le stockage chiffré du système :
/// Keychain sur iOS / macOS, Keystore sur Android, Credential Manager sous
/// Windows, libsecret sous Linux.
class SiteStore extends ChangeNotifier {
  static const _key = 'vigix.sites';
  static const _currentKey = 'vigix.current';
  final FlutterSecureStorage _storage;

  SiteStore([FlutterSecureStorage? storage]) : _storage = storage ?? const FlutterSecureStorage();

  List<Site> _sites = [];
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

  Future<void> remove(Site site) async {
    _sites.removeWhere((s) => s.id == site.id);
    if (_currentId == site.id) _currentId = _sites.isEmpty ? null : _sites.first.id;
    notifyListeners();
    await _save();
  }
}
