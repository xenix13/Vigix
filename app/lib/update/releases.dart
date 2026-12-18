import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart' as hash;
import 'package:cryptography/cryptography.dart';
import 'package:device_info_plus/device_info_plus.dart';
import 'package:ota_update/ota_update.dart';
import 'package:package_info_plus/package_info_plus.dart';

import '../i18n.dart';

/// Clé publique Ed25519 de l'éditeur (base64), fixée à la compilation :
/// --dart-define=VIGIX_PUBLIC_KEY=…
const publicKey = String.fromEnvironment('VIGIX_PUBLIC_KEY');

/// Dépôt public où sont publiées les versions (le code reste privé).
const releasesRepo = 'xenix13/vigix-releases';

/// Une version publiée.
class ReleaseInfo {
  final String version, notes, url;
  final bool prerelease;
  final Map<String, String> assets; // nom → adresse de téléchargement
  const ReleaseInfo({
    required this.version,
    required this.notes,
    required this.url,
    required this.prerelease,
    required this.assets,
  });
}

List<int>? _parse(String v) {
  final parts = v.split('-').first.split('.');
  if (parts.length != 3) return null;
  final out = parts.map(int.tryParse).toList();
  return out.contains(null) ? null : out.cast<int>();
}

/// Compare deux versions X.Y.Z (comme l'agent) : -1, 0 ou 1.
int compareVersions(String a, String b) {
  final pa = _parse(a), pb = _parse(b);
  if (pa == null || pb == null) return pa == pb ? 0 : (pa == null ? -1 : 1);
  for (var i = 0; i < 3; i++) {
    if (pa[i] != pb[i]) return pa[i] < pb[i] ? -1 : 1;
  }
  final sa = a.contains('-'), sb = b.contains('-');
  return sa == sb ? 0 : (sa ? -1 : 1);
}

Future<String> _getText(String url, {int max = 8 << 20}) async {
  final client = HttpClient()..connectionTimeout = const Duration(seconds: 10);
  try {
    final req = await client.getUrl(Uri.parse(url));
    req.headers.set('Accept', 'application/vnd.github+json');
    final resp = await req.close().timeout(const Duration(seconds: 20));
    if (resp.statusCode != 200) throw HttpException('HTTP ${resp.statusCode}');
    final body = await resp.transform(utf8.decoder).join().timeout(const Duration(seconds: 30));
    if (body.length > max) throw HttpException(tr('réponse trop grosse'));
    return body;
  } finally {
    client.close();
  }
}

/// La version la plus récente (pré-versions comprises tant que Vigix est en 0.x).
Future<ReleaseInfo> latestRelease() async {
  final list = jsonDecode(await _getText('https://api.github.com/repos/$releasesRepo/releases?per_page=20')) as List;
  ReleaseInfo? best;
  for (final r in list.cast<Map<String, dynamic>>()) {
    final v = (r['tag_name'] as String? ?? '').replaceFirst('v', '');
    if (r['draft'] == true || _parse(v) == null) continue;
    if (best != null && compareVersions(v, best.version) <= 0) continue;
    best = ReleaseInfo(
      version: v,
      notes: r['body'] as String? ?? '',
      url: r['html_url'] as String? ?? '',
      prerelease: r['prerelease'] as bool? ?? false,
      assets: {
        for (final a in (r['assets'] as List? ?? []).cast<Map<String, dynamic>>())
          a['name'] as String: a['browser_download_url'] as String,
      },
    );
  }
  if (best == null) throw StateError(tr('aucune version publiée'));
  return best;
}

/// Vérifie la signature de SHA256SUMS et renvoie nom → empreinte.
Future<Map<String, String>> verifySums(String sums, String sigB64, {String key = publicKey}) async {
  if (key.isEmpty) throw StateError(tr('cette version de l\'appli n\'a pas de clé de signature'));
  final ok = await Ed25519().verify(
    utf8.encode(sums),
    signature: Signature(
      base64.decode(sigB64.trim()),
      publicKey: SimplePublicKey(base64.decode(key), type: KeyPairType.ed25519),
    ),
  );
  if (!ok) throw StateError(tr('signature des mises à jour invalide : fichier refusé'));
  return {
    for (final line in const LineSplitter().convert(sums))
      if (line.trim().split(RegExp(r'\s+')).length == 2)
        line.trim().split(RegExp(r'\s+'))[1].replaceFirst('*', ''): line.trim().split(RegExp(r'\s+'))[0].toLowerCase(),
  };
}

/// Empreinte SHA-256 (hexadécimal) d'un contenu.
String sha256Hex(List<int> bytes) => hash.sha256.convert(bytes).toString();

/// Version de l'appli installée.
Future<String> appVersion() async => (await PackageInfo.fromPlatform()).version;

/// Mise à jour de l'appli Android : télécharge l'APK adapté au téléphone,
/// vérifie son empreinte (liste signée) et lance l'installation (l'utilisateur
/// confirme dans la fenêtre d'Android).
class AppUpdater {
  static bool get supported => Platform.isAndroid;

  static Future<String> _apkName() async {
    final abis = (await DeviceInfoPlugin().androidInfo).supportedAbis;
    return abis.contains('arm64-v8a') ? 'vigix-android.apk' : 'vigix-android-armv7.apk';
  }

  /// Événements : (progression 0–100 ou null, message).
  static Stream<(int?, String)> install(ReleaseInfo rel) async* {
    final name = await _apkName();
    final url = rel.assets[name];
    final sumsUrl = rel.assets['SHA256SUMS'], sigUrl = rel.assets['SHA256SUMS.sig'];
    if (url == null) throw StateError(tr('la version {0} ne fournit pas {1}', [rel.version, name]));
    if (sumsUrl == null || sigUrl == null) throw StateError(tr('la version {0} n\'est pas signée', [rel.version]));
    yield (null, tr('Vérification de la signature…'));
    final sums = await verifySums(await _getText(sumsUrl), await _getText(sigUrl, max: 4096));
    final want = sums[name];
    if (want == null) throw StateError(tr('{0} absent de la liste signée', [name]));
    await for (final e in OtaUpdate().execute(url, destinationFilename: 'vigix.apk', sha256checksum: want)) {
      switch (e.status) {
        case OtaStatus.DOWNLOADING:
          yield (int.tryParse(e.value ?? ''), tr('Téléchargement…'));
        case OtaStatus.INSTALLING:
          yield (100, tr('Installation : confirme dans la fenêtre d\'Android'));
        case OtaStatus.INSTALLATION_DONE:
          yield (100, tr('Installée'));
        case OtaStatus.CHECKSUM_ERROR:
          throw StateError(tr('empreinte incorrecte : fichier refusé'));
        case OtaStatus.PERMISSION_NOT_GRANTED_ERROR:
          throw StateError(tr('autorise Vigix à installer des applis (Paramètres → Applis → Vigix)'));
        case OtaStatus.ALREADY_RUNNING_ERROR:
          throw StateError(tr('une mise à jour est déjà en cours'));
        default:
          throw StateError(
            tr('mise à jour impossible ({0}{1})', [e.status.name, e.value == null ? '' : ' : ${e.value}']),
          );
      }
    }
  }
}
