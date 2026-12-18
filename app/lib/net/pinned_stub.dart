import '../i18n.dart';

/// Version web : un navigateur ne permet pas de vérifier l'empreinte d'un
/// certificat auto-signé. Seul le mode démonstration fonctionne sur le web.
Future<(int, String)> pinnedRequest(
  String method,
  Uri url, {
  required String token,
  required List<String> fingerprints,
  String? payload,
}) async =>
    throw VigixException(tr('Connexion directe indisponible dans le navigateur : utilise l\'appli mobile ou PC.'));

class VigixException implements Exception {
  final String message;
  final bool unreachable; // adresse injoignable : une autre adresse du site peut répondre
  const VigixException(this.message, {this.unreachable = false});
  @override
  String toString() => message;
}
