import '../models.dart';

/// Accès distant pair-à-pair : indisponible sur cette plateforme (web).
class P2PTransport {
  static bool get supported => false;
  static bool isOpen(Site site) => false;
  static final Map<String, String> lastError = {};
  static Future<(int, String)> request(Site site, String method, String path, String? payload) =>
      throw UnsupportedError('pair-à-pair indisponible');
  static void closeAll() {}
  static void closeSite(Site site) {}
}
