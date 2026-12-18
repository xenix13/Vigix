import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart';

import '../models.dart';
import '../i18n.dart';

/// Requête HTTPS vers un agent Vigix.
///
/// Le certificat de l'agent est auto-signé : on ne fait confiance à AUCUNE
/// autorité de certification (withTrustedRoots: false), si bien que chaque
/// certificat passe par badCertificateCallback, qui n'accepte que l'empreinte
/// enregistrée lors de l'appairage. Un faux serveur est donc refusé.
Future<(int, String)> pinnedRequest(
  String method,
  Uri url, {
  required String token,
  required List<String> fingerprints,
  String? payload,
}) async {
  final want = fingerprints.map(normalizeFingerprint).toSet();
  final client = HttpClient(context: SecurityContext(withTrustedRoots: false))
    ..connectionTimeout = const Duration(seconds: 4)
    ..badCertificateCallback = (cert, host, port) => want.contains(certFingerprint(cert.der));
  try {
    final req = await client.openUrl(method, url).timeout(const Duration(seconds: 15));
    req.headers.set(HttpHeaders.authorizationHeader, 'Bearer $token');
    if (payload != null) {
      req.headers.contentType = ContentType.json;
      req.write(payload);
    }
    final resp = await req.close().timeout(const Duration(seconds: 20));
    final body = await resp.transform(utf8.decoder).join();
    return (resp.statusCode, body);
  } on HandshakeException {
    throw VigixException(tr('Certificat inattendu : ce n\'est pas l\'agent appairé (ou il a été réinstallé).'));
  } on SocketException catch (e) {
    throw VigixException(tr('Agent injoignable ({0}).', [e.osError?.message ?? e.message]), unreachable: true);
  } on TimeoutException {
    throw VigixException(tr('Agent injoignable (pas de réponse).'), unreachable: true);
  } on HttpException catch (e) {
    throw VigixException(tr('Connexion interrompue ({0}).', [e.message]), unreachable: true);
  } finally {
    client.close(force: true);
  }
}

String certFingerprint(List<int> der) => normalizeFingerprint(sha256.convert(der).toString());

class VigixException implements Exception {
  final String message;
  final bool unreachable; // adresse injoignable : une autre adresse du site peut répondre
  const VigixException(this.message, {this.unreachable = false});
  @override
  String toString() => message;
}
