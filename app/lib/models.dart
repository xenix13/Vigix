/// Modèles de données de l'appli Vigix.
library;

import 'package:material_ui/material_ui.dart';

import 'theme/palette.dart';

/// Un site = un hub (ou un agent seul) auquel l'appli se connecte.
class Site {
  final String id;
  final String name;
  final String url; // https://ip:9100
  final String token;
  final String fingerprint; // empreinte SHA-256 du certificat, AB:CD:...
  final bool demo;
  final List<String> altUrls; // adresses de secours (VPN, autre réseau), essayées si url ne répond pas
  // Pile : adresses et certificats des agents qui peuvent prendre le relais du maître.
  final List<String> stackUrls;
  final List<String> stackFingerprints;
  // Canal de notifications chiffrées (transmis par le QR code de « vigix pair »).
  final String pushServer;
  final String pushTopic;
  final String pushKey;

  const Site({
    required this.id,
    required this.name,
    required this.url,
    required this.token,
    required this.fingerprint,
    this.demo = false,
    this.altUrls = const [],
    this.stackUrls = const [],
    this.stackFingerprints = const [],
    this.pushServer = '',
    this.pushTopic = '',
    this.pushKey = '',
  });

  bool get hasPush => pushTopic.isNotEmpty && pushKey.isNotEmpty;

  /// Toutes les adresses connues, principale en premier.
  /// Toutes les adresses connues : principale, secours saisis, puis agents de la pile.
  List<String> get urls => [
    url,
    ...{...altUrls, ...stackUrls}.where((u) => u != url),
  ];

  /// Certificats acceptés : celui du hub appairé et ceux des agents de sa pile.
  List<String> get fingerprints => [fingerprint, ...stackFingerprints];

  factory Site.fromJson(Map<String, dynamic> j) => Site(
    id: j['id'] as String,
    name: j['name'] as String,
    url: j['url'] as String,
    token: j['token'] as String,
    fingerprint: j['fingerprint'] as String,
    demo: j['demo'] as bool? ?? false,
    altUrls: (j['alt_urls'] as List<dynamic>? ?? []).map((e) => e as String).toList(),
    stackUrls: (j['stack_urls'] as List<dynamic>? ?? []).map((e) => e as String).toList(),
    stackFingerprints: (j['stack_fps'] as List<dynamic>? ?? []).map((e) => e as String).toList(),
    pushServer: j['push_server'] as String? ?? '',
    pushTopic: j['push_topic'] as String? ?? '',
    pushKey: j['push_key'] as String? ?? '',
  );

  Map<String, dynamic> toJson() => {
    'id': id,
    'name': name,
    'url': url,
    'token': token,
    'fingerprint': fingerprint,
    'demo': demo,
    'alt_urls': altUrls,
    'stack_urls': stackUrls,
    'stack_fps': stackFingerprints,
    'push_server': pushServer,
    'push_topic': pushTopic,
    'push_key': pushKey,
  };

  Site copyWith({String? name, List<String>? altUrls, List<String>? stackUrls, List<String>? stackFingerprints}) =>
      Site(
        id: id,
        name: name ?? this.name,
        url: url,
        token: token,
        fingerprint: fingerprint,
        demo: demo,
        altUrls: altUrls ?? this.altUrls,
        stackUrls: stackUrls ?? this.stackUrls,
        stackFingerprints: stackFingerprints ?? this.stackFingerprints,
        pushServer: pushServer,
        pushTopic: pushTopic,
        pushKey: pushKey,
      );

  /// Lit le contenu du QR code affiché par « vigix pair » :
  /// `vigix://pair?u=URL&t=JETON&f=EMPREINTE&n=NOM&a=URL2,URL3`
  static Site? fromPairingCode(String raw) {
    final uri = Uri.tryParse(raw.trim());
    if (uri == null || uri.scheme != 'vigix' || uri.host != 'pair') return null;
    final q = uri.queryParameters;
    final url = q['u'] ?? '';
    final token = q['t'] ?? '';
    final fp = normalizeFingerprint(q['f'] ?? '');
    if (!url.startsWith('https://') || token.length < 24 || fp.length != 95) return null;
    final alts = (q['a'] ?? '').split(',').map((e) => e.trim()).where((e) => e.startsWith('https://')).toList();
    return Site(
      id: DateTime.now().microsecondsSinceEpoch.toString(),
      name: (q['n'] ?? '').isNotEmpty ? q['n']! : Uri.parse(url).host,
      url: url,
      token: token,
      fingerprint: fp,
      altUrls: alts,
      pushServer: (q['ps'] ?? '').startsWith('https://') ? q['ps']! : '',
      pushTopic: q['pt'] ?? '',
      pushKey: q['pk'] ?? '',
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
    ok => Vx.ok,
    warning => Vx.warning,
    critical => Vx.critical,
    unknown => Vx.unknown,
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
  final double? value;
  final String unit;

  const Result({
    required this.check,
    required this.target,
    required this.status,
    required this.message,
    this.labels = const {},
    this.value,
    this.unit = '',
  });

  factory Result.fromJson(Map<String, dynamic> j) => Result(
    check: j['check'] as String? ?? '',
    target: j['target'] as String? ?? '',
    status: Status.parse(j['status'] as String?),
    message: j['message'] as String? ?? '',
    labels: (j['labels'] as Map<String, dynamic>? ?? {}).map((k, v) => MapEntry(k, '$v')),
    value: (j['value'] as num?)?.toDouble(),
    unit: j['unit'] as String? ?? '',
  );

  /// Alertes coupées pour cet élément (réglage « muted » ou « alert: false »).
  bool get muted => labels['no_alert'] == 'true';

  /// Identifiant stable : module + nom (tel que renvoyé par le hub).
  String get key => '$check|$target';

  Result withMuted(bool m) => Result(
    check: check,
    target: target,
    status: status,
    message: message,
    value: value,
    unit: unit,
    labels: {
      for (final e in labels.entries)
        if (e.key != 'no_alert') e.key: e.value,
      if (m) 'no_alert': 'true',
    },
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

  /// Nombre de mesures dans un état ; les éléments sans alerte ne comptent
  /// que comme « ok » s'ils fonctionnent, jamais comme problèmes.
  int count(Status s) =>
      results.where((r) => r.check != 'host' && r.status == s && (s == Status.ok || !r.muted)).length;

  /// Pire état parmi les éléments qui alertent.
  Status get worst =>
      results.where((r) => !r.muted).fold(Status.ok, (w, r) => r.status.severity > w.severity ? r.status : w);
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

/// Un point d'historique (moyenne sur une minute).
class HistoryPoint {
  final DateTime t;
  final double v;
  const HistoryPoint(this.t, this.v);
}

/// Historique d'une mesure chiffrée (/api/history).
class HistorySeries {
  final String check;
  final String target;
  final String agent; // vide = machine du hub
  final String unit;
  final List<HistoryPoint> points;

  const HistorySeries({
    required this.check,
    required this.target,
    required this.agent,
    required this.unit,
    required this.points,
  });

  factory HistorySeries.fromJson(Map<String, dynamic> j) => HistorySeries(
    check: j['check'] as String? ?? '',
    target: j['target'] as String? ?? '',
    agent: j['agent'] as String? ?? '',
    unit: j['unit'] as String? ?? '',
    points: (j['points'] as List<dynamic>? ?? [])
        .map(
          (p) => HistoryPoint(
            DateTime.fromMillisecondsSinceEpoch(((p as Map)['t'] as num).toInt() * 1000),
            (p['v'] as num).toDouble(),
          ),
        )
        .toList(),
  );

  String get shortTarget => target.replaceFirst(RegExp(r'^\[[^\]]+\]\s*'), '');
  double? get last => points.isEmpty ? null : points.last.v;
}

/// Une machine du site (le hub ou un agent) et ses mesures.
class Machine {
  final String host;
  final bool isHub;
  final List<Result> results = [];
  Result? link; // liaison hub → agent
  Result? identity; // adresses IP / MAC, physique ou virtuelle (module « host »)
  Machine(this.host, {required this.isHub});

  Status get worst {
    var w = link?.status == Status.critical ? Status.critical : Status.ok;
    for (final r in results) {
      if (!r.muted && r.status.severity > w.severity) w = r.status;
    }
    return w;
  }

  int get issues => results.where((r) => r.status != Status.ok && !r.muted).length;

  /// Valeur actuelle d'une ressource (« cpu », « ram »).
  double? resource(String target) {
    for (final r in results) {
      if (r.check == 'resources' && r.shortTarget == target) return r.value;
    }
    return null;
  }

  /// Filtre « agent » de /api/history : « - » pour le hub lui-même.
  String get historyKey => isHub ? '-' : host;

  /// Systèmes détectés, pour l'affichage (Proxmox, Docker, Windows…).
  List<String> get roles {
    final checks = results.map((r) => r.check).toSet();
    return [
      if (checks.contains('proxmox')) 'Proxmox',
      if (checks.contains('docker')) 'Docker',
      if (checks.contains('services')) 'Windows',
      if (checks.contains('smart')) 'SMART',
    ];
  }

  static List<Machine> fromStatus(SiteStatus s) {
    final map = <String, Machine>{};
    for (final r in s.results) {
      if (r.check == 'cible') continue;
      final host = r.agentOr(s.host);
      final m = map.putIfAbsent(host, () => Machine(host, isHub: host == s.host));
      if (r.check == 'agent') {
        m.link = r;
      } else if (r.check == 'host') {
        m.identity = r;
      } else {
        m.results.add(r);
      }
    }
    return map.values.toList()..sort((a, b) => a.isHub != b.isHub ? (a.isHub ? -1 : 1) : a.host.compareTo(b.host));
  }
}

/// Agent de la pile (maître ou secours).
class StackMember {
  final String id, host, url, fingerprint, role; // role : master | standby | offline
  final int priority;
  final bool self;
  const StackMember({
    required this.id,
    required this.host,
    required this.url,
    required this.fingerprint,
    required this.role,
    required this.priority,
    this.self = false,
  });

  bool get isMaster => role == 'master';
  bool get offline => role == 'offline';

  factory StackMember.fromJson(Map<String, dynamic> j) => StackMember(
    id: j['id'] as String,
    host: j['host'] as String? ?? '',
    url: j['url'] as String? ?? '',
    fingerprint: j['fingerprint'] as String? ?? '',
    role: j['role'] as String? ?? 'standby',
    priority: (j['priority'] as num?)?.toInt() ?? 100,
    self: j['self'] as bool? ?? false,
  );
}

/// La pile d'agents du site : un maître, des agents de secours.
class StackInfo {
  final String master, self;
  final bool preempt, editable;
  final List<StackMember> members;
  const StackInfo({
    required this.master,
    required this.self,
    required this.members,
    this.preempt = true,
    this.editable = false,
  });

  /// L'agent qui répond est-il en train d'assurer la relève ?
  bool get relay => master == self && members.any((m) => m.self && m.isMaster) && !editable;

  factory StackInfo.fromJson(Map<String, dynamic> j) => StackInfo(
    master: j['master'] as String? ?? '',
    self: j['self'] as String? ?? '',
    preempt: j['preempt'] as bool? ?? true,
    editable: j['editable'] as bool? ?? false,
    members: ((j['members'] as List<dynamic>?) ?? [])
        .map((e) => StackMember.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

/// Versions des agents de la pile et mise à jour en cours.
class AgentUpdates {
  final String current;
  final String? latest, checkError, url;
  final bool available, canUpdate, running;
  final String? target, error;
  final List<({String host, String version, bool online, bool self})> agents;
  final List<({String host, String from, String state, String? error})> steps;
  const AgentUpdates({
    required this.current,
    this.latest,
    this.checkError,
    this.url,
    this.available = false,
    this.canUpdate = false,
    this.running = false,
    this.target,
    this.error,
    this.agents = const [],
    this.steps = const [],
  });

  factory AgentUpdates.fromJson(Map<String, dynamic> j) {
    final up = (j['update'] as Map<String, dynamic>?) ?? {};
    return AgentUpdates(
      current: j['current'] as String? ?? '',
      latest: j['latest'] as String?,
      checkError: j['check_error'] as String?,
      url: j['url'] as String?,
      available: j['available'] as bool? ?? false,
      canUpdate: j['can_update'] as bool? ?? false,
      running: up['running'] as bool? ?? false,
      target: up['target'] as String?,
      error: up['error'] as String?,
      agents: [
        for (final a in (j['agents'] as List? ?? []).cast<Map<String, dynamic>>())
          (
            host: a['host'] as String? ?? '',
            version: a['version'] as String? ?? '',
            online: a['online'] as bool? ?? false,
            self: a['self'] as bool? ?? false,
          ),
      ],
      steps: [
        for (final st in (up['steps'] as List? ?? []).cast<Map<String, dynamic>>())
          (
            host: st['host'] as String? ?? '',
            from: st['from'] as String? ?? '',
            state: st['state'] as String? ?? 'waiting',
            error: st['error'] as String?,
          ),
      ],
    );
  }
}

/// Licence enregistrée sur un site (GET /api/license).
class SiteLicense {
  final String state; // none | valid | grace | expired
  final String plan; // offre en vigueur
  final bool trial;
  final bool autoRefresh; // l'agent renouvelle seul sa licence
  final String? email;
  final DateTime? expires;
  final DateTime? graceEnd;

  SiteLicense({
    required this.state,
    required this.plan,
    this.trial = false,
    this.autoRefresh = false,
    this.email,
    this.expires,
    this.graceEnd,
  });

  static DateTime? _t(Object? v) => v is num && v > 0 ? DateTime.fromMillisecondsSinceEpoch(v.toInt() * 1000) : null;

  factory SiteLicense.fromJson(Map<String, dynamic> j) => SiteLicense(
    state: j['state'] as String? ?? 'none',
    plan: j['plan'] as String? ?? 'free',
    trial: j['trial'] == true,
    autoRefresh: j['auto_refresh'] == true,
    email: j['email'] as String?,
    expires: _t(j['expires']),
    graceEnd: _t(j['grace_end']),
  );
}

/// Ligne de journal (/api/logs).
class LogEntry {
  final DateTime time;
  final int level; // syslog : 0 urgence … 7 débogage
  final String host;
  final String source;
  final String message;
  final Map<String, String> fields;
  final int count; // lignes identiques regroupées
  final DateTime? first;

  const LogEntry({
    required this.time,
    required this.level,
    required this.host,
    required this.source,
    required this.message,
    this.fields = const {},
    this.count = 1,
    this.first,
  });

  factory LogEntry.fromJson(Map<String, dynamic> j) {
    final first = (j['first'] as num?)?.toInt() ?? 0;
    return LogEntry(
      time: DateTime.fromMillisecondsSinceEpoch((j['t'] as num?)?.toInt() ?? 0),
      level: (j['l'] as num?)?.toInt() ?? 6,
      host: j['h'] as String? ?? '',
      source: j['s'] as String? ?? '',
      message: j['m'] as String? ?? '',
      fields: {for (final e in (j['f'] as Map<String, dynamic>? ?? {}).entries) e.key: '${e.value}'},
      count: (j['n'] as num?)?.toInt() ?? 1,
      first: first > 0 ? DateTime.fromMillisecondsSinceEpoch(first) : null,
    );
  }

  /// crit | err | warn | info | debug
  String get levelClass => logLevelClass(level);

  bool sameAs(LogEntry o) => host == o.host && source == o.source && message == o.message;
}

String logLevelClass(int l) => l <= 2
    ? 'crit'
    : l == 3
    ? 'err'
    : l == 4
    ? 'warn'
    : l <= 6
    ? 'info'
    : 'debug';

/// Barre de l'histogramme des journaux.
class LogBar {
  final DateTime time;
  final int crit, err, warn, info;
  const LogBar(this.time, this.crit, this.err, this.warn, this.info);
  int get total => crit + err + warn + info;

  factory LogBar.fromJson(Map<String, dynamic> j) => LogBar(
    DateTime.fromMillisecondsSinceEpoch((j['t'] as num?)?.toInt() ?? 0),
    (j['crit'] as num?)?.toInt() ?? 0,
    (j['err'] as num?)?.toInt() ?? 0,
    (j['warn'] as num?)?.toInt() ?? 0,
    (j['info'] as num?)?.toInt() ?? 0,
  );
}

/// Réponse d'une recherche dans les journaux.
class LogResult {
  final List<LogEntry> entries;
  final int total;
  final Map<String, int> levels;
  final List<(String, int)> hosts;
  final List<LogBar> hist;
  final bool more;
  final Map<String, String> errors; // agents injoignables

  const LogResult({
    this.entries = const [],
    this.total = 0,
    this.levels = const {},
    this.hosts = const [],
    this.hist = const [],
    this.more = false,
    this.errors = const {},
  });

  factory LogResult.fromJson(Map<String, dynamic> j) => LogResult(
    entries: [for (final e in j['entries'] as List<dynamic>? ?? []) LogEntry.fromJson(e as Map<String, dynamic>)],
    total: (j['total'] as num?)?.toInt() ?? 0,
    levels: {for (final e in (j['levels'] as Map<String, dynamic>? ?? {}).entries) e.key: (e.value as num).toInt()},
    hosts: [
      for (final h in j['hosts'] as List<dynamic>? ?? [])
        ((h as Map)['name'] as String? ?? '', (h['n'] as num?)?.toInt() ?? 0),
    ],
    hist: [for (final b in j['hist'] as List<dynamic>? ?? []) LogBar.fromJson(b as Map<String, dynamic>)],
    more: j['more'] == true,
    errors: {for (final e in (j['errors'] as Map<String, dynamic>? ?? {}).entries) e.key: '${e.value}'},
  );
}

/// Message fréquent (parties variables remplacées par « * »).
class LogPattern {
  final String host, source, text, example;
  final int count, level;
  const LogPattern(this.host, this.source, this.text, this.example, this.count, this.level);

  factory LogPattern.fromJson(Map<String, dynamic> j) => LogPattern(
    j['h'] as String? ?? '',
    j['s'] as String? ?? '',
    j['text'] as String? ?? '',
    j['example'] as String? ?? '',
    (j['n'] as num?)?.toInt() ?? 0,
    (j['l'] as num?)?.toInt() ?? 6,
  );
}
