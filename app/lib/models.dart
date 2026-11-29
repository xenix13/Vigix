/// Modèles de données de l'appli Vigix.
library;

import 'package:material_ui/material_ui.dart';

/// Un site = un hub (ou un agent seul) auquel l'appli se connecte.
class Site {
  final String id;
  final String name;
  final String url; // https://ip:9100
  final String token;
  final String fingerprint; // empreinte SHA-256 du certificat, AB:CD:...
  final bool demo;

  const Site({
    required this.id,
    required this.name,
    required this.url,
    required this.token,
    required this.fingerprint,
    this.demo = false,
  });

  factory Site.fromJson(Map<String, dynamic> j) => Site(
    id: j['id'] as String,
    name: j['name'] as String,
    url: j['url'] as String,
    token: j['token'] as String,
    fingerprint: j['fingerprint'] as String,
    demo: j['demo'] as bool? ?? false,
  );

  Map<String, dynamic> toJson() => {
    'id': id,
    'name': name,
    'url': url,
    'token': token,
    'fingerprint': fingerprint,
    'demo': demo,
  };

  Site copyWith({String? name}) =>
      Site(id: id, name: name ?? this.name, url: url, token: token, fingerprint: fingerprint, demo: demo);

  /// Lit le contenu du QR code affiché par « vigix pair » :
  /// `vigix://pair?u=URL&t=JETON&f=EMPREINTE&n=NOM`
  static Site? fromPairingCode(String raw) {
    final uri = Uri.tryParse(raw.trim());
    if (uri == null || uri.scheme != 'vigix' || uri.host != 'pair') return null;
    final q = uri.queryParameters;
    final url = q['u'] ?? '';
    final token = q['t'] ?? '';
    final fp = normalizeFingerprint(q['f'] ?? '');
    if (!url.startsWith('https://') || token.length < 24 || fp.length != 95) return null;
    return Site(
      id: DateTime.now().microsecondsSinceEpoch.toString(),
      name: (q['n'] ?? '').isNotEmpty ? q['n']! : Uri.parse(url).host,
      url: url,
      token: token,
      fingerprint: fp,
    );
  }
}

/// Met une empreinte au format AB:CD:... (accepte minuscules et absence de « : »).
String normalizeFingerprint(String fp) {
  final hex = fp.toUpperCase().replaceAll(RegExp(r'[^0-9A-F]'), '');
  if (hex.length != 64) return fp.toUpperCase();
  final parts = <String>[];
  for (var i = 0; i < hex.length; i += 2) {
    parts.add(hex.substring(i, i + 2));
  }
  return parts.join(':');
}

enum Status {
  ok,
  warning,
  critical,
  unknown;

  static Status parse(String? s) => switch (s) {
    'ok' => Status.ok,
    'warning' => Status.warning,
    'critical' => Status.critical,
    _ => Status.unknown,
  };

  /// Gravité, pour trier les problèmes en premier.
  int get severity => switch (this) {
    critical => 3,
    warning => 2,
    unknown => 1,
    ok => 0,
  };

  String get label => switch (this) {
    ok => 'OK',
    warning => 'Attention',
    critical => 'Critique',
    unknown => 'Inconnu',
  };

  Color get color => switch (this) {
    ok => const Color(0xFF2E9E5B),
    warning => const Color(0xFFE0A100),
    critical => const Color(0xFFD64545),
    unknown => const Color(0xFF8A8F98),
  };

  IconData get icon => switch (this) {
    ok => Icons.check_circle,
    warning => Icons.warning_amber_rounded,
    critical => Icons.error,
    unknown => Icons.help_outline,
  };
}

/// Une mesure remontée par un agent (voir check.Result côté Go).
class Result {
  final String check;
  final String target;
  final Status status;
  final String message;
  final Map<String, String> labels;

  const Result({
    required this.check,
    required this.target,
    required this.status,
    required this.message,
    this.labels = const {},
  });

  factory Result.fromJson(Map<String, dynamic> j) => Result(
    check: j['check'] as String? ?? '',
    target: j['target'] as String? ?? '',
    status: Status.parse(j['status'] as String?),
    message: j['message'] as String? ?? '',
    labels: (j['labels'] as Map<String, dynamic>? ?? {}).map((k, v) => MapEntry(k, '$v')),
  );

  /// Machine d'origine : celle du hub si l'étiquette « agent » est absente.
  String agentOr(String hubHost) => labels['agent'] ?? hubHost;

  /// Nom sans le préfixe « [machine] » ajouté par le hub.
  String get shortTarget => target.replaceFirst(RegExp(r'^\[[^\]]+\]\s*'), '');
}

/// État complet renvoyé par /api/status.
class SiteStatus {
  final String site;
  final String host;
  final DateTime? collectedAt;
  final List<Result> results;

  const SiteStatus({required this.site, required this.host, this.collectedAt, required this.results});

  factory SiteStatus.fromJson(Map<String, dynamic> j) => SiteStatus(
    site: j['site'] as String? ?? '',
    host: j['host'] as String? ?? '',
    collectedAt: DateTime.tryParse(j['collected_at'] as String? ?? '')?.toLocal(),
    results: (j['results'] as List<dynamic>? ?? []).map((e) => Result.fromJson(e as Map<String, dynamic>)).toList(),
  );

  int count(Status s) => results.where((r) => r.status == s).length;

  Status get worst => results.fold(Status.ok, (w, r) => r.status.severity > w.severity ? r.status : w);
}

/// Agent connu du hub (/api/agents).
class Member {
  final String id;
  final String host;
  final String url;
  final bool accepted;
  final DateTime? lastSeen;
  final String lastError;

  const Member({
    required this.id,
    required this.host,
    required this.url,
    required this.accepted,
    this.lastSeen,
    this.lastError = '',
  });

  factory Member.fromJson(Map<String, dynamic> j) => Member(
    id: j['id'] as String,
    host: j['host'] as String? ?? '',
    url: j['url'] as String? ?? '',
    accepted: j['accepted'] as bool? ?? false,
    lastSeen: DateTime.tryParse(j['last_seen'] as String? ?? '')?.toLocal(),
    lastError: j['last_error'] as String? ?? '',
  );
}
