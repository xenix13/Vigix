/// Modèles de données de l'appli Vigix.
library;

import 'package:material_ui/material_ui.dart';

import 'theme/palette.dart';
import 'i18n.dart';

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
  // Adresse publique du site (vue d'Internet), annoncée par le hub ; affichée dans la liste.
  final String publicIp;
  // Garder l'adresse publique comme adresse de secours (redirection de port sur la box),
  // mise à jour toute seule quand elle change (changement d'opérateur, nouvelle box).
  final bool followPublic;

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
    this.publicIp = '',
    this.followPublic = false,
  });

  /// Adresse de connexion par l'adresse publique, sur le même port que l'adresse principale.
  String publicUrl(String ip) {
    final port = Uri.tryParse(url)?.port ?? 9100;
    return 'https://${ip.contains(':') ? '[$ip]' : ip}:${port == 0 ? 9100 : port}';
  }

  /// Ce que la liste des sites affiche : l'adresse publique si connue, sinon la locale.
  String get shownAddress => publicIp.isNotEmpty ? publicIp : url.replaceFirst(RegExp(r'^https?://'), '');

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
    publicIp: j['public_ip'] as String? ?? '',
    followPublic: j['follow_public'] as bool? ?? false,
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
    'public_ip': publicIp,
    'follow_public': followPublic,
  };

  Site copyWith({
    String? name,
    String? url,
    List<String>? altUrls,
    List<String>? stackUrls,
    List<String>? stackFingerprints,
    String? publicIp,
    bool? followPublic,
  }) => Site(
    id: id,
    name: name ?? this.name,
    url: url ?? this.url,
    token: token,
    fingerprint: fingerprint,
    demo: demo,
    altUrls: altUrls ?? this.altUrls,
    stackUrls: stackUrls ?? this.stackUrls,
    stackFingerprints: stackFingerprints ?? this.stackFingerprints,
    pushServer: pushServer,
    pushTopic: pushTopic,
    pushKey: pushKey,
    publicIp: publicIp ?? this.publicIp,
    followPublic: followPublic ?? this.followPublic,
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
    warning => tr('Attention'),
    critical => tr('Critique'),
    unknown => tr('Inconnu'),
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
  String get shortTarget => trTarget(target.replaceFirst(RegExp(r'^\[[^\]]+\]\s*'), ''));
}

/// État complet renvoyé par /api/status.
class SiteStatus {
  final String site;
  final String host;
  final DateTime? collectedAt;
  final List<Result> results;
  final String publicIp; // adresse publique du site, "" si inconnue (agent ancien, UDP bloqué)

  const SiteStatus({
    required this.site,
    required this.host,
    this.collectedAt,
    required this.results,
    this.publicIp = '',
  });

  factory SiteStatus.fromJson(Map<String, dynamic> j) => SiteStatus(
    site: j['site'] as String? ?? '',
    host: j['host'] as String? ?? '',
    collectedAt: DateTime.tryParse(j['collected_at'] as String? ?? '')?.toLocal(),
    results: (j['results'] as List<dynamic>? ?? []).map((e) => Result.fromJson(e as Map<String, dynamic>)).toList(),
    publicIp: j['public_ip'] as String? ?? '',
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
      if (checks.contains('hyperv')) 'Hyper-V',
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
  final String category; // Sécurité, Réseau… (classement de l'agent)

  const LogEntry({
    required this.time,
    required this.level,
    required this.host,
    required this.source,
    required this.message,
    this.fields = const {},
    this.count = 1,
    this.first,
    this.category = '',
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
      category: j['c'] as String? ?? '',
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
  final Map<String, int> categories; // lignes par catégorie

  const LogResult({
    this.entries = const [],
    this.total = 0,
    this.levels = const {},
    this.hosts = const [],
    this.hist = const [],
    this.more = false,
    this.errors = const {},
    this.categories = const {},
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
    categories: {
      for (final e in (j['categories'] as Map<String, dynamic>? ?? {}).entries)
        if (e.key.isNotEmpty) e.key: (e.value as num).toInt(),
    },
  );
}

/// Message fréquent (parties variables remplacées par « * »).
class LogPattern {
  final String host, source, text, example;
  final int count, level;
  final String category;
  final DateTime? first, last;
  const LogPattern(
    this.host,
    this.source,
    this.text,
    this.example,
    this.count,
    this.level, {
    this.category = '',
    this.first,
    this.last,
  });

  factory LogPattern.fromJson(Map<String, dynamic> j) {
    DateTime? ms(Object? v) => (v as num?) == null || v == 0 ? null : DateTime.fromMillisecondsSinceEpoch(v!.toInt());
    return LogPattern(
      j['h'] as String? ?? '',
      j['s'] as String? ?? '',
      j['text'] as String? ?? '',
      j['example'] as String? ?? '',
      (j['n'] as num?)?.toInt() ?? 0,
      (j['l'] as num?)?.toInt() ?? 6,
      category: j['c'] as String? ?? '',
      first: ms(j['first']),
      last: ms(j['last']),
    );
  }
}

/// Règle de classement des journaux ajoutée par l'utilisateur.
class LogRule {
  final String category;
  final List<String> keywords, eventIds, sources;
  const LogRule({required this.category, this.keywords = const [], this.eventIds = const [], this.sources = const []});

  factory LogRule.fromJson(Map<String, dynamic> j) => LogRule(
    category: j['category'] as String? ?? '',
    keywords: [for (final k in j['keywords'] as List<dynamic>? ?? []) '$k'],
    eventIds: [for (final k in j['event_ids'] as List<dynamic>? ?? []) '$k'],
    sources: [for (final k in j['sources'] as List<dynamic>? ?? []) '$k'],
  );

  Map<String, dynamic> toJson() => {
    'category': category,
    if (keywords.isNotEmpty) 'keywords': keywords,
    if (eventIds.isNotEmpty) 'event_ids': eventIds,
    if (sources.isNotEmpty) 'sources': sources,
  };

  String get summary => [
    if (keywords.isNotEmpty) tr('mots : {0}', [keywords.join(', ')]),
    if (eventIds.isNotEmpty) tr('événements : {0}', [eventIds.join(', ')]),
    if (sources.isNotEmpty) tr('sources : {0}', [sources.join(', ')]),
  ].join(' · ');
}

/// Catégories de journaux connues de l'agent, et règles de l'utilisateur.
class LogCategories {
  final List<String> categories;
  final List<LogRule> rules;
  const LogCategories({this.categories = defaultLogCategories, this.rules = const []});

  factory LogCategories.fromJson(Map<String, dynamic> j) => LogCategories(
    categories: [for (final c in j['categories'] as List<dynamic>? ?? defaultLogCategories) '$c'],
    rules: [for (final r in j['rules'] as List<dynamic>? ?? []) LogRule.fromJson(r as Map<String, dynamic>)],
  );
}

const defaultLogCategories = [
  'Sécurité',
  'Système',
  'Réseau',
  'Sauvegardes',
  'Matériel',
  'Mises à jour',
  'Applications',
  'Autres',
];

/// Débit entre deux adresses (octets par seconde), /api/flows.
class FlowPair {
  final String a, b;
  final double ab, ba; // a → b, b → a
  final int proto, port;
  const FlowPair(this.a, this.b, this.ab, this.ba, {this.proto = 0, this.port = 0});

  factory FlowPair.fromJson(Map<String, dynamic> j) => FlowPair(
    j['a'] as String? ?? '',
    j['b'] as String? ?? '',
    (j['ab'] as num?)?.toDouble() ?? 0,
    (j['ba'] as num?)?.toDouble() ?? 0,
    proto: (j['proto'] as num?)?.toInt() ?? 0,
    port: (j['port'] as num?)?.toInt() ?? 0,
  );

  double get total => ab + ba;
}

/// Source de mesure des flux (NetFlow d'une passerelle, connexions d'un agent).
class FlowSource {
  final String name, kind, note;
  final DateTime? last;
  const FlowSource(this.name, this.kind, this.note, this.last);
}

/// Réponse de /api/flows.
class FlowView {
  final List<FlowPair> pairs; // en direct
  final List<FlowPair> top; // octets sur la dernière heure
  final double wanIn, wanOut; // octets par seconde
  final List<(DateTime, double, double)> hist; // Internet, par minute
  final Map<String, String> names; // noms DNS des adresses publiques
  final List<FlowSource> sources;
  final Map<String, String> errors;

  const FlowView({
    this.pairs = const [],
    this.top = const [],
    this.wanIn = 0,
    this.wanOut = 0,
    this.hist = const [],
    this.names = const {},
    this.sources = const [],
    this.errors = const {},
  });

  factory FlowView.fromJson(Map<String, dynamic> j) {
    final wan = j['wan'] as Map<String, dynamic>? ?? const {};
    DateTime? ms(Object? v) => v is num && v > 0 ? DateTime.fromMillisecondsSinceEpoch(v.toInt()) : null;
    return FlowView(
      pairs: [for (final p in j['pairs'] as List<dynamic>? ?? []) FlowPair.fromJson(p as Map<String, dynamic>)],
      top: [for (final p in j['top'] as List<dynamic>? ?? []) FlowPair.fromJson(p as Map<String, dynamic>)],
      wanIn: (wan['in'] as num?)?.toDouble() ?? 0,
      wanOut: (wan['out'] as num?)?.toDouble() ?? 0,
      hist: [
        for (final h in j['hist'] as List<dynamic>? ?? [])
          (
            ms((h as Map)['t']) ?? DateTime.now(),
            (h['in'] as num?)?.toDouble() ?? 0,
            (h['out'] as num?)?.toDouble() ?? 0,
          ),
      ],
      names: {for (final e in (j['names'] as Map<String, dynamic>? ?? {}).entries) e.key: '${e.value}'},
      sources: [
        for (final s in j['sources'] as List<dynamic>? ?? [])
          FlowSource(
            (s as Map)['name'] as String? ?? '',
            s['kind'] as String? ?? '',
            s['note'] as String? ?? '',
            ms(s['last']),
          ),
      ],
      errors: {for (final e in (j['errors'] as Map<String, dynamic>? ?? {}).entries) e.key: '${e.value}'},
    );
  }

  /// Au moins une source a mesuré quelque chose.
  bool get measuring => sources.any((s) => s.last != null);
}

/// Adresse publique (Internet), même règle que l'agent.
bool isPublicIp(String ip) {
  final p = ip.split('.');
  if (p.length == 4) {
    final n = p.map((x) => int.tryParse(x) ?? -1).toList();
    if (n.any((x) => x < 0 || x > 255)) return false;
    final (a, b) = (n[0], n[1]);
    if (a == 10 || a == 127 || a == 0 || a >= 224) return false;
    if (a == 172 && b >= 16 && b <= 31) return false;
    if (a == 192 && b == 168) return false;
    if (a == 169 && b == 254) return false;
    if (a == 100 && b >= 64 && b <= 127) return false;
    return true;
  }
  final l = ip.toLowerCase();
  if (!l.contains(':')) return false;
  return !(l.startsWith('fe8') ||
      l.startsWith('fe9') ||
      l.startsWith('fea') ||
      l.startsWith('feb') ||
      l.startsWith('fc') ||
      l.startsWith('fd') ||
      l.startsWith('ff') ||
      l == '::1' ||
      l.startsWith('::'));
}

/// Débit lisible (octets par seconde → bits).
String formatRate(double bytesPerSec) {
  final b = bytesPerSec * 8;
  String n(double v) => v < 10 ? decimal(v, 1) : v.round().toString();
  if (b >= 1e9) return '${n(b / 1e9)} Gb/s';
  if (b >= 1e6) return '${n(b / 1e6)} Mb/s';
  if (b >= 1e3) return '${(b / 1e3).round()} kb/s';
  return '${b.round()} b/s';
}

/// Une adresse publique avec qui le site échange, située sur le globe (/api/geo).
class GeoPoint {
  final String ip, name, city, cc, country, org, local;
  final double lat, lon, inRate, outRate; // octets/s
  final int hour; // octets sur l'heure
  final int asn;
  final bool isNew;

  const GeoPoint({
    required this.ip,
    required this.lat,
    required this.lon,
    this.name = '',
    this.city = '',
    this.cc = '',
    this.country = '',
    this.org = '',
    this.local = '',
    this.inRate = 0,
    this.outRate = 0,
    this.hour = 0,
    this.asn = 0,
    this.isNew = false,
  });

  factory GeoPoint.fromJson(Map<String, dynamic> j) => GeoPoint(
    ip: j['ip'] as String? ?? '',
    lat: (j['lat'] as num?)?.toDouble() ?? 0,
    lon: (j['lon'] as num?)?.toDouble() ?? 0,
    name: j['name'] as String? ?? '',
    city: j['city'] as String? ?? '',
    cc: j['cc'] as String? ?? '',
    country: j['country'] as String? ?? '',
    org: j['org'] as String? ?? '',
    local: j['local'] as String? ?? '',
    inRate: (j['in'] as num?)?.toDouble() ?? 0,
    outRate: (j['out'] as num?)?.toDouble() ?? 0,
    hour: (j['hour'] as num?)?.toInt() ?? 0,
    asn: (j['asn'] as num?)?.toInt() ?? 0,
    isNew: j['new'] == true,
  );

  /// Nom à afficher : opérateur, sinon nom DNS, sinon l'adresse.
  String get label => org.isNotEmpty ? _shortOrg(org) : (name.isNotEmpty ? name : ip);
  String get place => [city, country].where((s) => s.isNotEmpty).join(', ');
  double get live => inRate + outRate;

  static String _shortOrg(String o) => o
      .replaceAll(RegExp(r',?\s+(Inc\.?|LLC|Ltd\.?|S\.?A\.?S?\.?|GmbH|B\.V\.|Corporation|Corp\.?|Limited)$'), '')
      .trim();
}

/// Réponse de /api/geo.
class GeoView {
  final String state, note, attribution;
  final GeoPoint? home;
  final List<GeoPoint> points;
  final int unknown;

  const GeoView({
    this.state = 'off',
    this.note = '',
    this.attribution = '',
    this.home,
    this.points = const [],
    this.unknown = 0,
  });

  factory GeoView.fromJson(Map<String, dynamic> j) {
    final h = j['home'] as Map<String, dynamic>?;
    return GeoView(
      state: j['state'] as String? ?? 'off',
      note: j['note'] as String? ?? '',
      attribution: j['attribution'] as String? ?? '',
      home: h == null ? null : GeoPoint.fromJson({...h, 'ip': ''}),
      points: [for (final p in j['points'] as List<dynamic>? ?? []) GeoPoint.fromJson(p as Map<String, dynamic>)],
      unknown: (j['unknown'] as num?)?.toInt() ?? 0,
    );
  }
}

/// Appareil vu sur le réseau par Protect.
class ProtectDevice {
  final String mac, vendor;
  final List<String> ips;
  final DateTime first, last;
  final bool approved, private;

  const ProtectDevice({
    required this.mac,
    this.vendor = '',
    this.ips = const [],
    required this.first,
    required this.last,
    this.approved = false,
    this.private = false,
  });

  factory ProtectDevice.fromJson(Map<String, dynamic> j) {
    DateTime t(Object? v) => DateTime.fromMillisecondsSinceEpoch(((v as num?)?.toInt() ?? 0) * 1000);
    return ProtectDevice(
      mac: j['mac'] as String? ?? '',
      vendor: j['vendor'] as String? ?? '',
      ips: [for (final ip in j['ips'] as List<dynamic>? ?? []) '$ip'],
      first: t(j['first']),
      last: t(j['last']),
      approved: j['approved'] as bool? ?? false,
      private: j['private'] as bool? ?? false,
    );
  }

  String get ip => ips.isEmpty ? '' : ips.first;
}

/// Réponse de /api/protect.
class ProtectView {
  final bool enabled;
  final DateTime? learningUntil;
  final List<ProtectDevice> devices;

  const ProtectView({this.enabled = false, this.learningUntil, this.devices = const []});

  factory ProtectView.fromJson(Map<String, dynamic> j) => ProtectView(
    enabled: j['enabled'] as bool? ?? false,
    learningUntil: DateTime.tryParse(j['learning_until'] as String? ?? '')?.toLocal(),
    devices: [for (final d in j['devices'] as List<dynamic>? ?? []) ProtectDevice.fromJson(d as Map<String, dynamic>)],
  );
}

/// Nouvelle adresse possible du hub : null si l'adresse enregistrée figure
/// toujours parmi celles qu'il annonce (simplement injoignable d'ici, en déplacement).
List<String>? relocationCandidates(String current, List<String> announced) {
  String norm(String u) => u.trim().toLowerCase().replaceAll(RegExp(r'/+$'), '');
  final list = [
    for (final a in announced)
      if (a.startsWith('https://')) norm(a),
  ];
  if (list.isEmpty || list.contains(norm(current))) return null;
  return list;
}

/// Envoi des journaux vers Graylog (réglage).
class ForwardConfig {
  final String format; // syslog (RFC 5424) | syslog-bsd (RFC 3164) | gelf (Graylog)
  final String host;
  final int port;
  final String protocol; // udp | tcp | tls
  final String minLevel; // erreur | avertissement | info | debug

  const ForwardConfig({
    this.format = 'syslog',
    required this.host,
    this.port = 514,
    this.protocol = 'udp',
    this.minLevel = 'info',
  });

  /// Port habituel d'un format et d'un transport.
  static int defaultPort(String format, String protocol) => format == 'gelf' ? 12201 : (protocol == 'tls' ? 6514 : 514);

  factory ForwardConfig.fromJson(Map<String, dynamic> j) {
    // Sans format : réglage d'un agent d'avant le syslog, donc Graylog.
    final format = (j['format'] as String?)?.isNotEmpty == true ? j['format'] as String : 'gelf';
    final protocol = (j['protocol'] as String?)?.isNotEmpty == true ? j['protocol'] as String : 'udp';
    return ForwardConfig(
      format: format,
      host: j['host'] as String? ?? '',
      port: (j['port'] as num?)?.toInt() ?? defaultPort(format, protocol),
      protocol: protocol,
      minLevel: (j['min_level'] as String?)?.isNotEmpty == true ? j['min_level'] as String : 'info',
    );
  }

  Map<String, dynamic> toJson() => {
    'format': format,
    'host': host,
    'port': port,
    'protocol': protocol,
    'min_level': minLevel,
  };
}

/// État de l'envoi sur un agent.
class ForwardStatus {
  final ForwardConfig? config;
  final int sent, dropped;
  final String error;
  final DateTime? lastOk;

  const ForwardStatus({this.config, this.sent = 0, this.dropped = 0, this.error = '', this.lastOk});

  factory ForwardStatus.fromJson(Map<String, dynamic> j) {
    final last = (j['last_ok'] as num?)?.toInt() ?? 0;
    return ForwardStatus(
      config: j['config'] is Map<String, dynamic> ? ForwardConfig.fromJson(j['config'] as Map<String, dynamic>) : null,
      sent: (j['sent'] as num?)?.toInt() ?? 0,
      dropped: (j['dropped'] as num?)?.toInt() ?? 0,
      error: j['error'] as String? ?? '',
      lastOk: last > 0 ? DateTime.fromMillisecondsSinceEpoch(last) : null,
    );
  }
}

/// Réponse de /api/logs/forward : le hub, et les autres agents du site.
class ForwardView {
  final ForwardStatus hub;
  final List<(String host, ForwardStatus? status, String error)> agents;

  const ForwardView({required this.hub, this.agents = const []});

  factory ForwardView.fromJson(Map<String, dynamic> j) => ForwardView(
    hub: ForwardStatus.fromJson(j),
    agents: [
      for (final a in j['agents'] as List<dynamic>? ?? [])
        (
          (a as Map<String, dynamic>)['host'] as String? ?? '',
          a['status'] is Map<String, dynamic> ? ForwardStatus.fromJson(a['status'] as Map<String, dynamic>) : null,
          a['error'] as String? ?? '',
        ),
    ],
  );
}

/// Panne en cours, expliquée par l'agent (offres payantes).
class Incident {
  final String target;
  final DateTime? since;
  final String cause; // équipement en amont tombé avant lui
  final int impact; // appareils en aval touchés
  final String text;

  const Incident({required this.target, this.since, this.cause = '', this.impact = 0, required this.text});

  factory Incident.fromJson(Map<String, dynamic> j) => Incident(
    target: j['target'] as String? ?? '',
    since: DateTime.tryParse(j['since'] as String? ?? '')?.toLocal(),
    cause: j['cause'] as String? ?? '',
    impact: (j['impact'] as num?)?.toInt() ?? 0,
    text: j['text'] as String? ?? '',
  );
}

/// Relevé quotidien d'une sauvegarde (90 jours).
class BackupDay {
  final String date; // AAAA-MM-JJ
  final Status status;
  final double ageH; // -1 : aucun point valide
  final int points;
  final int size;

  const BackupDay({required this.date, required this.status, this.ageH = -1, this.points = 0, this.size = 0});

  factory BackupDay.fromJson(Map<String, dynamic> j) => BackupDay(
    date: j['date'] as String? ?? '',
    status: Status.parse(j['status'] as String?),
    ageH: (j['age_h'] as num?)?.toDouble() ?? -1,
    points: (j['points'] as num?)?.toInt() ?? 0,
    size: (j['size'] as num?)?.toInt() ?? 0,
  );
}

/// Contrôle approfondi d'une sauvegarde (VM, conteneur, tâche Hyper Backup).
class BackupItem {
  final String target;
  final String source;
  final String host; // agent qui la voit
  final Status status;
  final String message;
  final DateTime? last;
  final DateTime? oldest;
  final double ageH;
  final int points;
  final int size;
  final int medianSize;
  final double duration; // secondes
  final double medianDuration;
  final int failures;
  final List<String> anomalies;
  final List<BackupDay> history;

  const BackupItem({
    required this.target,
    this.source = '',
    this.host = '',
    this.status = Status.unknown,
    this.message = '',
    this.last,
    this.oldest,
    this.ageH = -1,
    this.points = 0,
    this.size = 0,
    this.medianSize = 0,
    this.duration = 0,
    this.medianDuration = 0,
    this.failures = 0,
    this.anomalies = const [],
    this.history = const [],
  });

  factory BackupItem.fromJson(Map<String, dynamic> j, {String host = ''}) => BackupItem(
    target: j['target'] as String? ?? '',
    source: j['source'] as String? ?? '',
    host: host,
    status: Status.parse(j['status'] as String?),
    message: j['message'] as String? ?? '',
    last: DateTime.tryParse(j['last'] as String? ?? '')?.toLocal(),
    oldest: DateTime.tryParse(j['oldest'] as String? ?? '')?.toLocal(),
    ageH: (j['age_h'] as num?)?.toDouble() ?? -1,
    points: (j['points'] as num?)?.toInt() ?? 0,
    size: (j['size'] as num?)?.toInt() ?? 0,
    medianSize: (j['median_size'] as num?)?.toInt() ?? 0,
    duration: (j['duration_s'] as num?)?.toDouble() ?? 0,
    medianDuration: (j['median_duration_s'] as num?)?.toDouble() ?? 0,
    failures: (j['failures'] as num?)?.toInt() ?? 0,
    anomalies: [for (final a in j['anomalies'] as List<dynamic>? ?? []) a as String],
    history: [for (final d in j['history'] as List<dynamic>? ?? []) BackupDay.fromJson(d as Map<String, dynamic>)],
  );
}

/// Sauvegardes du site, avec les agents injoignables.
class BackupsView {
  final List<BackupItem> items;
  final Map<String, String> errors; // agent → erreur
  const BackupsView({this.items = const [], this.errors = const {}});

  factory BackupsView.fromJson(Map<String, dynamic> j) {
    final items = <BackupItem>[];
    final errors = <String, String>{};
    for (final a in j['agents'] as List<dynamic>? ?? []) {
      final m = a as Map<String, dynamic>;
      final host = m['host'] as String? ?? '';
      if ((m['error'] as String? ?? '').isNotEmpty) errors[host] = m['error'] as String;
      for (final i in m['items'] as List<dynamic>? ?? []) {
        items.add(BackupItem.fromJson(i as Map<String, dynamic>, host: host));
      }
    }
    return BackupsView(items: items, errors: errors);
  }
}

/// Un rapport mensuel disponible.
class ReportMonth {
  final String month; // AAAA-MM
  final String title;
  final bool current;
  final DateTime? sent;
  const ReportMonth({required this.month, required this.title, this.current = false, this.sent});

  factory ReportMonth.fromJson(Map<String, dynamic> j) => ReportMonth(
    month: j['month'] as String? ?? '',
    title: j['title'] as String? ?? '',
    current: j['current'] as bool? ?? false,
    sent: DateTime.tryParse(j['sent'] as String? ?? '')?.toLocal(),
  );
}

class ReportsList {
  final List<ReportMonth> months;
  final bool email; // un serveur e-mail est configuré
  const ReportsList({this.months = const [], this.email = false});

  factory ReportsList.fromJson(Map<String, dynamic> j) => ReportsList(
    months: [for (final m in j['months'] as List<dynamic>? ?? []) ReportMonth.fromJson(m as Map<String, dynamic>)],
    email: j['email'] as bool? ?? false,
  );
}

/// Contenu d'un rapport mensuel.
class ReportSummary {
  final String month, title, site, downTotal;
  final bool current;
  final DateTime? sent;
  final double availability;
  final List<({String target, double percent, String down})> devices;
  final List<({String target, DateTime? start, String duration, bool ongoing, String text})> incidents;
  final List<({String target, Status status, int okDays, int badDays, String info})> backups;
  final int backupsOk;
  final List<({String info, DateTime? first})> newDevices;
  final List<({String host, String message})> updates;

  const ReportSummary({
    required this.month,
    required this.title,
    this.site = '',
    this.downTotal = '',
    this.current = false,
    this.sent,
    this.availability = 100,
    this.devices = const [],
    this.incidents = const [],
    this.backups = const [],
    this.backupsOk = 0,
    this.newDevices = const [],
    this.updates = const [],
  });

  factory ReportSummary.fromJson(Map<String, dynamic> j) {
    List<Map<String, dynamic>> list(String k) => [
      for (final e in j[k] as List<dynamic>? ?? []) e as Map<String, dynamic>,
    ];
    DateTime? date(Object? v) => DateTime.tryParse(v as String? ?? '')?.toLocal();
    return ReportSummary(
      month: j['month'] as String? ?? '',
      title: j['title'] as String? ?? '',
      site: j['site'] as String? ?? '',
      downTotal: j['down_total'] as String? ?? '',
      current: j['current'] as bool? ?? false,
      sent: date(j['sent']),
      availability: (j['availability'] as num?)?.toDouble() ?? 100,
      devices: [
        for (final d in list('devices'))
          (
            target: d['target'] as String? ?? '',
            percent: (d['percent'] as num?)?.toDouble() ?? 100,
            down: d['down'] as String? ?? '',
          ),
      ],
      incidents: [
        for (final i in list('incidents'))
          (
            target: i['target'] as String? ?? '',
            start: date(i['start']),
            duration: i['duration'] as String? ?? '',
            ongoing: i['ongoing'] as bool? ?? false,
            text: i['text'] as String? ?? '',
          ),
      ],
      backups: [
        for (final b in list('backups'))
          (
            target: b['target'] as String? ?? '',
            status: Status.parse(b['status'] as String?),
            okDays: (b['ok_days'] as num?)?.toInt() ?? 0,
            badDays: (b['bad_days'] as num?)?.toInt() ?? 0,
            info: b['info'] as String? ?? '',
          ),
      ],
      backupsOk: (j['backups_ok'] as num?)?.toInt() ?? 0,
      newDevices: [for (final d in list('new_devices')) (info: d['info'] as String? ?? '', first: date(d['first']))],
      updates: [
        for (final u in list('updates')) (host: u['host'] as String? ?? '', message: u['message'] as String? ?? ''),
      ],
    );
  }
}

/// Incident de l'historique : une alerte, de son début réel à son retour à la normale.
class HistoryEvent {
  final String check;
  final String target;
  final Status status; // le pire état atteint
  final String message;
  final DateTime start;
  final DateTime? end; // vide : en cours

  const HistoryEvent({
    required this.check,
    required this.target,
    required this.status,
    this.message = '',
    required this.start,
    this.end,
  });

  factory HistoryEvent.fromJson(Map<String, dynamic> j) => HistoryEvent(
    check: j['check'] as String? ?? '',
    target: j['target'] as String? ?? '',
    status: Status.parse(j['status'] as String?),
    message: j['message'] as String? ?? '',
    start: DateTime.tryParse(j['start'] as String? ?? '')?.toLocal() ?? DateTime.now(),
    end: DateTime.tryParse(j['end'] as String? ?? '')?.toLocal(),
  );

  bool get ongoing => end == null;
  Duration get duration => (end ?? DateTime.now()).difference(start);

  /// Nom affiché : « srv-web » pour « agent srv-web ».
  String get name => trTarget(target.replaceFirst(RegExp(r'^\[[^\]]+\]\s*'), '').replaceFirst(RegExp(r'^agent '), ''));
}

/// Port d'un équipement interrogé en SNMP.
class SnmpPort {
  final int index;
  final String name, alias;
  final bool up, admin;
  final int speedMbps;
  final double inBps, outBps;
  final int errors;
  final List<String> macs, devices;

  const SnmpPort({
    required this.index,
    required this.name,
    this.alias = '',
    this.up = false,
    this.admin = true,
    this.speedMbps = 0,
    this.inBps = 0,
    this.outBps = 0,
    this.errors = 0,
    this.macs = const [],
    this.devices = const [],
  });

  factory SnmpPort.fromJson(Map<String, dynamic> j) => SnmpPort(
    index: (j['index'] as num?)?.toInt() ?? 0,
    name: j['name'] as String? ?? '',
    alias: j['alias'] as String? ?? '',
    up: j['up'] == true,
    admin: j['admin'] != false,
    speedMbps: (j['speed_mbps'] as num?)?.toInt() ?? 0,
    inBps: (j['in_bps'] as num?)?.toDouble() ?? 0,
    outBps: (j['out_bps'] as num?)?.toDouble() ?? 0,
    errors: (j['errors'] as num?)?.toInt() ?? 0,
    macs: [for (final m in j['macs'] as List<dynamic>? ?? []) '$m'],
    devices: [for (final d in j['devices'] as List<dynamic>? ?? []) '$d'],
  );

  /// Occupation du port (0 à 1), d'après le plus chargé des deux sens.
  double get load => speedMbps <= 0 ? 0 : ((inBps > outBps ? inBps : outBps) / (speedMbps * 1e6)).clamp(0, 1);
}

/// Équipement interrogé en SNMP : identité, durée de marche, ports.
class SnmpDevice {
  final String target, name, descr, error;
  final int uptimeS;
  final List<SnmpPort> ports;

  const SnmpDevice({
    required this.target,
    this.name = '',
    this.descr = '',
    this.error = '',
    this.uptimeS = 0,
    this.ports = const [],
  });

  factory SnmpDevice.fromJson(Map<String, dynamic> j) => SnmpDevice(
    target: j['target'] as String? ?? '',
    name: j['name'] as String? ?? '',
    descr: j['descr'] as String? ?? '',
    error: j['error'] as String? ?? '',
    uptimeS: (j['uptime_s'] as num?)?.toInt() ?? 0,
    ports: [for (final p in j['ports'] as List<dynamic>? ?? []) SnmpPort.fromJson(p as Map<String, dynamic>)],
  );
}
