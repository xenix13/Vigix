import 'dart:convert';

import 'package:cryptography/cryptography.dart';

/// Déchiffre un message de l'agent (alert.Seal côté Go) :
/// base64url(nonce de 12 octets ‖ texte chiffré ‖ étiquette GCM de 16 octets), AES-256-GCM.
/// Renvoie null si le message est illisible ou ne vient pas de ce hub.
Future<Map<String, dynamic>?> openSealed(String keyB64, String sealed) async {
  try {
    final key = base64Url.decode(base64Url.normalize(keyB64));
    final raw = base64Url.decode(base64Url.normalize(sealed.trim()));
    if (key.length != 32 || raw.length < 12 + 16) return null;
    final box = SecretBox(
      raw.sublist(12, raw.length - 16),
      nonce: raw.sublist(0, 12),
      mac: Mac(raw.sublist(raw.length - 16)),
    );
    final plain = await AesGcm.with256bits().decrypt(box, secretKey: SecretKey(key));
    return jsonDecode(utf8.decode(plain)) as Map<String, dynamic>;
  } catch (_) {
    return null;
  }
}
