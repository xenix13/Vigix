import 'dart:convert';
import 'dart:isolate';
import 'dart:math';
import 'dart:typed_data';

import 'package:cryptography/cryptography.dart';

/// Chiffrement de bout en bout du compte (même principe que Bitwarden) :
///
///  - clé maîtresse = PBKDF2-SHA256(mot de passe, sel = e-mail, n itérations), calculée dans l'appli ;
///  - empreinte d'accès = HKDF(clé maîtresse, « vigix-auth ») : seule elle part au serveur ;
///  - clé de chiffrement = HKDF(clé maîtresse, « vigix-enc ») : chiffre la clé du coffre ;
///  - clé du coffre : aléatoire, chiffre les sites (AES-256-GCM).
///
/// Le serveur ne voit ni le mot de passe ni les sites. Changer de mot de passe
/// rechiffre seulement la clé du coffre.
class AccountKeys {
  final String authHash; // base64url
  final Uint8List encKey;
  AccountKeys(this.authHash, this.encKey);
}

final _aes = AesGcm.with256bits();

String _b64url(List<int> b) => base64Url.encode(b).replaceAll('=', '');

/// Calcul coûteux (une à quelques secondes) : fait hors du fil de l'interface.
Future<AccountKeys> deriveKeys(String email, String password, int iterations) => Isolate.run(() async {
  final master = await Pbkdf2(
    macAlgorithm: Hmac.sha256(),
    iterations: iterations,
    bits: 256,
  ).deriveKeyFromPassword(password: password, nonce: utf8.encode(email.trim().toLowerCase()));
  Future<List<int>> sub(String info) async => (await Hkdf(
    hmac: Hmac.sha256(),
    outputLength: 32,
  ).deriveKey(secretKey: master, nonce: const [], info: utf8.encode(info))).extractBytes();
  return AccountKeys(_b64url(await sub('vigix-auth')), Uint8List.fromList(await sub('vigix-enc')));
});

Uint8List randomKey() {
  final r = Random.secure();
  return Uint8List.fromList(List.generate(32, (_) => r.nextInt(256)));
}

/// Chiffre : base64(nonce ‖ chiffré ‖ étiquette).
Future<String> sealBytes(List<int> key, List<int> clear) async {
  final box = await _aes.encrypt(clear, secretKey: SecretKey(key));
  return base64.encode(box.concatenation());
}

Future<Uint8List> openBytes(List<int> key, String sealed) async {
  final box = SecretBox.fromConcatenation(base64.decode(sealed), nonceLength: 12, macLength: 16);
  return Uint8List.fromList(await _aes.decrypt(box, secretKey: SecretKey(key)));
}

Future<String> sealJson(List<int> key, Object value) => sealBytes(key, utf8.encode(jsonEncode(value)));

Future<Object?> openJson(List<int> key, String sealed) async => jsonDecode(utf8.decode(await openBytes(key, sealed)));
