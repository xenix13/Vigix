import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';
import '../theme/palette.dart';
import '../widgets/common.dart';
import 'log_forward.dart';
import 'log_rules.dart';
import '../i18n.dart';

const _mono = 'monospace';

/// Couleurs et libellés des niveaux de journal.
({String label, Color fg, Color bg, Color bar}) logLevelStyle(String c) => switch (c) {
  'crit' => (label: tr('Critique'), fg: const Color(0xFF1A0E0E), bg: const Color(0xFFFFB3B3), bar: Colors.white),
  'err' => (label: tr('Erreur'), fg: Vx.critical, bg: const Color(0xFF2E1517), bar: Vx.critical),
  'warn' => (label: tr('Avert.'), fg: Vx.warning, bg: const Color(0xFF2B2210), bar: Vx.warning),
  'debug' => (label: tr('Débogage'), fg: Vx.dim, bg: Vx.raised, bar: Vx.track),
  _ => (label: 'Info', fg: Vx.accentSoft, bg: Vx.accentBg, bar: Vx.accentLine),
};

/// Façons de voir les journaux.
enum LogView { summary, hosts, all }

enum LogPeriod {
  hour('1 h', Duration(hours: 1)),
  day('24 h', Duration(hours: 24)),
  week('7 j', Duration(days: 7));

  const LogPeriod(this.label, this.duration);
  final String label;
  final Duration duration;
}

/// Journaux du site : recherche, filtres, histogramme, lignes dépliables, mode en direct.
class LogsScreen extends StatefulWidget {
  final Site site;
  final String? host; // ouvert depuis la fiche d'un hôte
  final List<String> hosts; // ouvert depuis une alerte
  final String? query;
  // Onglet de l'accueil (sans barre de titre) : ne relève qu'une fois affiché.
  final ValueListenable<bool>? visible;
  const LogsScreen({super.key, required this.site, this.host, this.hosts = const [], this.query, this.visible});

  bool get embedded => visible != null;

  @override
  State<LogsScreen> createState() => _LogsScreenState();
}

class _LogsScreenState extends State<LogsScreen> {
  late final VigixApi _api = VigixApi(widget.site);
  late final _search = TextEditingController(text: widget.query ?? '');
  LogPeriod _period = LogPeriod.day;
  final Set<String> _levels = {};
  final Set<String> _cats = {}; // catégories retenues
  // Ouvert depuis une alerte ou une fiche : directement les lignes.
  late LogView _view = (widget.query ?? '').isNotEmpty || widget.hosts.isNotEmpty || widget.host != null
      ? LogView.all
      : LogView.summary;
  List<LogPattern> _summary = []; // avertissements et plus, regroupés
  late final Set<String> _hosts = {?widget.host, ...widget.hosts};
  List<Result> _alerts = []; // alertes en cours sur les journaux
  (DateTime, DateTime)? _window; // « voir le contexte » : période fixe

  LogResult? _res;
  List<LogEntry> _entries = [];
  List<LogPattern> _patterns = [];
  bool _loading = true;
  bool _loadingMore = false;
  Object? _error;
  int? _open;
  bool _live = true;
  Timer? _timer;
  int _tick = 0;

  @override
  void initState() {
    super.initState();
    _load();
    _timer = Timer.periodic(const Duration(seconds: 5), (_) => _poll());
  }

  @override
  void dispose() {
    _timer?.cancel();
    _search.dispose();
    super.dispose();
  }

  /// Recherche envoyée à l'agent : texte saisi + puces.
  String get _query {
    final parts = <String>[_search.text.trim()];
    if (_levels.isNotEmpty) {
      parts.add(
        'niveau:${_levels.map((l) => const {'crit': 'critique', 'err': 'erreur', 'warn': 'avert', 'info': 'info'}[l]).join(',')}',
      );
    }
    if (_hosts.isNotEmpty) parts.add('hôte:${_hosts.map((h) => h.contains(' ') ? '"$h"' : h).join(',')}');
    if (_cats.isNotEmpty) parts.add('cat:"${_cats.join(',')}"');
    return parts.where((p) => p.isNotEmpty).join(' ');
  }

  /// Résumé : seulement ce qui mérite d'être lu (avertissements et plus).
  String get _summaryQuery {
    final parts = <String>[_search.text.trim(), 'niveau:avert+'];
    if (_hosts.isNotEmpty) parts.add('hôte:${_hosts.map((h) => h.contains(' ') ? '"$h"' : h).join(',')}');
    if (_cats.isNotEmpty) parts.add('cat:"${_cats.join(',')}"');
    return parts.where((p) => p.isNotEmpty).join(' ');
  }

  (DateTime, DateTime) get _range {
    final w = _window;
    if (w != null) return w;
    final now = DateTime.now();
    return (now.subtract(_period.duration), now);
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    final (since, until) = _range;
    try {
      final res = await _api.logs(query: _query, since: since, until: until);
      final pats = await _api.logPatterns(query: _query, since: since, until: until).catchError((_) => <LogPattern>[]);
      final summary = await _api
          .logPatterns(query: _summaryQuery, since: since, until: until, all: true)
          .catchError((_) => <LogPattern>[]);
      final alerts = await _api
          .status()
          .then((s) => s.results.where((r) => r.check == 'journaux' && r.status != Status.ok && !r.muted).toList())
          .catchError((_) => <Result>[]);
      if (!mounted) return;
      setState(() {
        _res = res;
        _entries = res.entries;
        _patterns = pats;
        _summary = summary;
        _alerts = alerts;
        _open = null;
      });
    } catch (e) {
      if (mounted) setState(() => _error = e);
    }
    if (mounted) setState(() => _loading = false);
  }

  /// Mode en direct : nouvelles lignes toutes les 5 s, compteurs toutes les minutes.
  Future<void> _poll() async {
    if (!_live || _loading || _window != null || !mounted || widget.visible?.value == false) return;
    if (++_tick % 12 == 0) return _refreshQuiet();
    final newest = _entries.isEmpty ? _range.$1 : _entries.first.time.add(const Duration(milliseconds: 1));
    try {
      final res = await _api.logs(query: _query, since: newest, limit: 100);
      if (!mounted || res.entries.isEmpty) return;
      setState(() {
        final merged = [...res.entries];
        final rest = [..._entries];
        if (rest.isNotEmpty && merged.isNotEmpty && merged.last.sameAs(rest.first)) {
          final a = merged.removeLast();
          final b = rest.removeAt(0);
          merged.add(
            LogEntry(
              time: a.time,
              level: a.level,
              host: a.host,
              source: a.source,
              message: a.message,
              fields: a.fields,
              count: a.count + b.count,
              first: b.first ?? b.time,
            ),
          );
        }
        _entries = [...merged, ...rest];
        if (_open != null) _open = _open! + res.entries.length - (merged.length < res.entries.length ? 1 : 0);
      });
    } catch (_) {}
  }

  Future<void> _refreshQuiet() async {
    final (since, until) = _range;
    try {
      final res = await _api.logs(query: _query, since: since, until: until);
      if (mounted && _open == null) {
        setState(() {
          _res = res;
          _entries = res.entries;
        });
      }
    } catch (_) {}
  }

  Future<void> _older() async {
    if (_entries.isEmpty) return;
    setState(() => _loadingMore = true);
    final last = _entries.last;
    final before = (last.first ?? last.time);
    try {
      final res = await _api.logs(query: _query, since: _range.$1, until: before);
      if (mounted) {
        setState(() {
          _entries = [..._entries, ...res.entries];
          _res = LogResult(
            entries: _entries,
            total: _res!.total,
            levels: _res!.levels,
            hosts: _res!.hosts,
            hist: _res!.hist,
            more: res.more,
            errors: _res!.errors,
            categories: _res!.categories,
          );
        });
      }
    } catch (e) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('$e')));
    }
    if (mounted) setState(() => _loadingMore = false);
  }

  void _context(LogEntry e) {
    setState(() {
      _window = (e.time.subtract(const Duration(minutes: 5)), e.time.add(const Duration(minutes: 5)));
      _levels.clear();
      _search.clear();
      _hosts
        ..clear()
        ..add(e.host);
    });
    _load();
  }

  @override
  Widget build(BuildContext context) {
    final res = _res;
    final t = Theme.of(context).textTheme;
    final live = FilterChip(
      avatar: _LiveDot(on: _live),
      label: Text(tr('En direct')),
      selected: _live,
      showCheckmark: false,
      onSelected: (v) => setState(() => _live = v),
    );
    final forward = Padding(
      padding: const EdgeInsets.only(right: 8),
      child: ActionChip(
        key: const Key('logs-forward'),
        tooltip: tr('Envoyer les journaux vers un serveur syslog ou Graylog'),
        avatar: const Icon(Icons.forward_to_inbox_outlined, size: 18),
        label: Text(tr('Transfert')),
        onPressed: () =>
            Navigator.of(context).push(MaterialPageRoute(builder: (_) => LogForwardScreen(site: widget.site))),
      ),
    );
    final rules = Padding(
      padding: const EdgeInsets.only(right: 8),
      child: ActionChip(
        key: const Key('logs-rules'),
        tooltip: tr('Règles de classement (mots clés, numéros d\'événement)'),
        avatar: const Icon(Icons.rule, size: 18),
        label: Text(tr('Classement')),
        onPressed: () async {
          await Navigator.of(context).push(MaterialPageRoute(builder: (_) => LogRulesScreen(api: _api)));
          _load();
        },
      ),
    );
    return Scaffold(
      appBar: widget.embedded
          ? null
          : AppBar(
              title: Text(tr('Journaux')),
              actions: [
                IconButton(
                  key: const Key('logs-rules-icon'),
                  tooltip: tr('Classement des journaux (mots clés, numéros d\'événement)'),
                  icon: const Icon(Icons.rule),
                  onPressed: () async {
                    await Navigator.of(context).push(MaterialPageRoute(builder: (_) => LogRulesScreen(api: _api)));
                    _load();
                  },
                ),
                forward,
                if (_window == null) Padding(padding: const EdgeInsets.only(right: 8), child: live),
              ],
            ),
      body: RefreshIndicator(
        onRefresh: _load,
        child: ListView(
          padding: const EdgeInsets.fromLTRB(16, 4, 16, 32),
          children: [
            if (widget.embedded)
              Padding(
                padding: const EdgeInsets.only(bottom: 6),
                child: SingleChildScrollView(
                  scrollDirection: Axis.horizontal,
                  reverse: true,
                  child: Row(children: [rules, forward, if (_window == null) live]),
                ),
              ),
            TextField(
              key: const Key('logs-search'),
              controller: _search,
              style: const TextStyle(fontFamily: _mono, fontSize: 14),
              textInputAction: TextInputAction.search,
              decoration: InputDecoration(
                hintText: tr('Rechercher (ex. sauvegarde -cron)'),
                prefixIcon: const Icon(Icons.search),
                suffixIcon: _search.text.isEmpty
                    ? null
                    : IconButton(
                        tooltip: tr('Effacer'),
                        icon: const Icon(Icons.close),
                        onPressed: () {
                          _search.clear();
                          _load();
                        },
                      ),
                border: const OutlineInputBorder(),
                isDense: true,
              ),
              onChanged: (_) => setState(() {}),
              onSubmitted: (_) => _load(),
            ),
            for (final a in _alerts) _AlertCard(result: a, onTap: () => _focus(a)),
            const SizedBox(height: 10),
            if (_window == null) ...[
              SegmentedButton<LogView>(
                key: const Key('logs-view'),
                // Sans icônes : les trois libellés tiennent sur une ligne, même sur un petit téléphone.
                segments: [
                  for (final (v, label) in [
                    (LogView.summary, tr('Résumé')),
                    (LogView.hosts, tr('Équipements')),
                    (LogView.all, tr('Tout')),
                  ])
                    ButtonSegment(
                      value: v,
                      label: Text(label, maxLines: 1, softWrap: false, overflow: TextOverflow.fade),
                    ),
                ],
                selected: {_view},
                showSelectedIcon: false,
                onSelectionChanged: (v) => setState(() => _view = v.first),
              ),
              const SizedBox(height: 10),
            ],
            if (_window != null)
              _ContextBanner(
                window: _window!,
                host: _hosts.join(', '),
                onClose: () {
                  setState(() => _window = null);
                  _load();
                },
              )
            else
              SegmentedButton<LogPeriod>(
                segments: [for (final p in LogPeriod.values) ButtonSegment(value: p, label: Text(p.label))],
                selected: {_period},
                showSelectedIcon: false,
                onSelectionChanged: (v) {
                  setState(() => _period = v.first);
                  _load();
                },
              ),
            const SizedBox(height: 10),
            _categoryChips(res),
            if (_view == LogView.summary && _window == null) ...[
              if (_loading) const LinearProgressIndicator(),
              if (_error != null) ErrorText(_error!),
              _SummaryView(patterns: _summary, onOpen: _openPattern),
            ] else if (_view == LogView.hosts && _window == null) ...[
              if (_loading) const LinearProgressIndicator(),
              if (_error != null) ErrorText(_error!),
              _HostsView(hosts: res?.hosts ?? const [], summary: _summary, onOpen: _openHost),
            ] else ...[
              _chips(res),
              if (res != null && res.errors.isNotEmpty) ...[
                const SizedBox(height: 10),
                Text(
                  tr('Sans réponse : {0}. Leurs journaux ne sont pas affichés.', [res.errors.keys.join(', ')]),
                  style: t.bodySmall?.copyWith(color: Vx.warning),
                ),
              ],
              const SizedBox(height: 12),
              if (res != null) _Histogram(bars: res.hist, total: res.total),
              if (_loading) const Padding(padding: EdgeInsets.only(top: 8), child: LinearProgressIndicator()),
              if (_error != null) Padding(padding: const EdgeInsets.only(top: 16), child: ErrorText(_error!)),
              if (_patterns.isNotEmpty && _window == null) _Patterns(patterns: _patterns, onPick: _searchFor),
              const SizedBox(height: 8),
              if (!_loading && _error == null && _entries.isEmpty)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 40),
                  child: Text(
                    tr('Aucune ligne pour cette recherche.'),
                    textAlign: TextAlign.center,
                    style: t.bodyMedium?.copyWith(color: Vx.muted),
                  ),
                ),
              for (var i = 0; i < _entries.length; i++)
                _LogRow(
                  key: ValueKey('${_entries[i].time.millisecondsSinceEpoch}-${_entries[i].host}-$i'),
                  entry: _entries[i],
                  open: _open == i,
                  onTap: () => setState(() => _open = _open == i ? null : i),
                  onContext: () => _context(_entries[i]),
                ),
              if (res != null && res.more && _entries.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(top: 12),
                  child: OutlinedButton(
                    onPressed: _loadingMore ? null : _older,
                    child: Text(_loadingMore ? tr('Chargement…') : tr('Lignes plus anciennes')),
                  ),
                ),
            ],
          ],
        ),
      ),
    );
  }

  /// Du résumé aux lignes : l'équipement et le message choisis.
  void _openPattern(LogPattern p) {
    setState(() {
      _view = LogView.all;
      _hosts
        ..clear()
        ..add(p.host);
      _search.text = _Patterns._searchText(p.text);
    });
    _load();
  }

  void _openHost(String host) {
    setState(() {
      _view = LogView.all;
      _hosts
        ..clear()
        ..add(host);
    });
    _load();
  }

  /// Puces des catégories, avec le nombre de lignes de la période.
  Widget _categoryChips(LogResult? res) {
    final counts = res?.categories ?? const <String, int>{};
    final cats = [
      for (final c in defaultLogCategories)
        if ((counts[c] ?? 0) > 0 || _cats.contains(c)) c,
      for (final c in counts.keys)
        if (!defaultLogCategories.contains(c)) c, // catégories de l'utilisateur
    ];
    if (cats.isEmpty) return const SizedBox.shrink();
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: SingleChildScrollView(
        scrollDirection: Axis.horizontal,
        child: Row(
          spacing: 8,
          children: [
            for (final c in cats)
              FilterChip(
                key: Key('cat-$c'),
                avatar: Icon(logCategoryIcon(c), size: 16),
                label: Text('$c  ${_fmt(counts[c] ?? 0)}'),
                selected: _cats.contains(c),
                showCheckmark: false,
                onSelected: (v) {
                  setState(() => v ? _cats.add(c) : _cats.remove(c));
                  _load();
                },
              ),
          ],
        ),
      ),
    );
  }

  /// Montre les lignes d'une alerte : sa recherche, sur ses hôtes.
  void _focus(Result a) {
    setState(() {
      _search.text = a.labels['query'] ?? '';
      _levels.clear();
      _hosts
        ..clear()
        ..addAll(a.labels['hosts']?.split(',').where((h) => h.isNotEmpty) ?? const []);
    });
    _load();
  }

  void _searchFor(String text) {
    _search.text = text;
    _load();
  }

  Widget _chips(LogResult? res) {
    final lv = res?.levels ?? const {};
    Widget level(String c) {
      final s = logLevelStyle(c);
      final on = _levels.contains(c);
      return FilterChip(
        avatar: Container(
          width: 9,
          height: 9,
          decoration: BoxDecoration(color: c == 'info' ? Vx.accent : s.bar, shape: BoxShape.circle),
        ),
        label: Text('${c == 'warn' ? 'Avertissement' : s.label}  ${_fmt(lv[c] ?? 0)}'),
        selected: on,
        showCheckmark: false,
        onSelected: (v) {
          setState(() => v ? _levels.add(c) : _levels.remove(c));
          _load();
        },
      );
    }

    final hosts = [...?res?.hosts.map((h) => h.$1)];
    for (final h in _hosts) {
      if (!hosts.contains(h)) hosts.insert(0, h);
    }
    final counts = {for (final h in res?.hosts ?? const <(String, int)>[]) h.$1: h.$2};
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          child: Row(
            spacing: 8,
            children: [
              for (final c in ['crit', 'err', 'warn', 'info']) level(c),
            ],
          ),
        ),
        if (hosts.isNotEmpty) ...[
          const SizedBox(height: 8),
          SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            child: Row(
              spacing: 8,
              children: [
                for (final h in hosts.take(12))
                  FilterChip(
                    label: Text(counts[h] == null ? h : '$h  ${_fmt(counts[h]!)}'),
                    selected: _hosts.contains(h),
                    showCheckmark: false,
                    onSelected: (v) {
                      setState(() => v ? _hosts.add(h) : _hosts.remove(h));
                      _load();
                    },
                  ),
              ],
            ),
          ),
        ],
      ],
    );
  }
}

String _fmt(int n) {
  final s = '$n';
  if (s.length <= 3) return s;
  final b = StringBuffer();
  for (var i = 0; i < s.length; i++) {
    if (i > 0 && (s.length - i) % 3 == 0) b.write(' ');
    b.write(s[i]);
  }
  return b.toString();
}

String _time(DateTime d) {
  final now = DateTime.now();
  String two(int v) => v.toString().padLeft(2, '0');
  final hms = '${two(d.hour)}:${two(d.minute)}:${two(d.second)}';
  if (d.year == now.year && d.month == now.month && d.day == now.day) return hms;
  return '${two(d.day)}/${two(d.month)} $hms';
}

class _LiveDot extends StatefulWidget {
  final bool on;
  const _LiveDot({required this.on});
  @override
  State<_LiveDot> createState() => _LiveDotState();
}

class _LiveDotState extends State<_LiveDot> with SingleTickerProviderStateMixin {
  late final AnimationController _c = AnimationController(vsync: this, duration: const Duration(milliseconds: 1600));

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final still = MediaQuery.of(context).disableAnimations;
    if (widget.on && !still && !_c.isAnimating) _c.repeat();
    if ((!widget.on || still) && _c.isAnimating) _c.stop();
  }

  @override
  void didUpdateWidget(_LiveDot old) {
    super.didUpdateWidget(old);
    didChangeDependencies();
  }

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => AnimatedBuilder(
    animation: _c,
    builder: (_, _) => Container(
      width: 9,
      height: 9,
      decoration: BoxDecoration(
        color: widget.on ? Vx.ok : Vx.dim,
        shape: BoxShape.circle,
        boxShadow: widget.on
            ? [
                BoxShadow(
                  color: Vx.ok.withValues(alpha: 0.6 * (1 - _c.value)),
                  spreadRadius: 7 * _c.value,
                ),
              ]
            : null,
      ),
    ),
  );
}

class _ContextBanner extends StatelessWidget {
  final (DateTime, DateTime) window;
  final String host;
  final VoidCallback onClose;
  const _ContextBanner({required this.window, required this.host, required this.onClose});

  @override
  Widget build(BuildContext context) => Container(
    padding: const EdgeInsets.fromLTRB(14, 6, 4, 6),
    decoration: BoxDecoration(
      color: Vx.accentBg,
      borderRadius: BorderRadius.circular(12),
      border: Border.all(color: Vx.accentLine),
    ),
    child: Row(
      children: [
        Expanded(
          child: Text(
            tr('Contexte de {0} : {1} → {2}', [host, _time(window.$1), _time(window.$2)]),
            style: Theme.of(context).textTheme.bodyMedium,
          ),
        ),
        TextButton(onPressed: onClose, child: Text(tr('Revenir'))),
      ],
    ),
  );
}

/// Histogramme empilé par niveau.
class _Histogram extends StatelessWidget {
  final List<LogBar> bars;
  final int total;
  const _Histogram({required this.bars, required this.total});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    String hm(DateTime d) => '${d.hour.toString().padLeft(2, '0')}:${d.minute.toString().padLeft(2, '0')}';
    return Container(
      padding: const EdgeInsets.fromLTRB(12, 12, 12, 8),
      decoration: BoxDecoration(
        color: Vx.panel,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: Vx.border),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text('${_fmt(total)} lignes', style: t.labelLarge),
          const SizedBox(height: 8),
          Semantics(
            label: tr('Volume des journaux sur la période'),
            child: SizedBox(
              height: 56,
              width: double.infinity,
              child: CustomPaint(painter: _HistPainter(bars)),
            ),
          ),
          if (bars.length > 1) ...[
            const SizedBox(height: 4),
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                Text(hm(bars.first.time), style: t.labelSmall?.copyWith(color: Vx.dim)),
                Text(hm(bars[bars.length ~/ 2].time), style: t.labelSmall?.copyWith(color: Vx.dim)),
                Text('maintenant', style: t.labelSmall?.copyWith(color: Vx.dim)),
              ],
            ),
          ],
        ],
      ),
    );
  }
}

class _HistPainter extends CustomPainter {
  final List<LogBar> bars;
  _HistPainter(this.bars);

  @override
  void paint(Canvas canvas, Size size) {
    if (bars.isEmpty) return;
    final top = bars.map((b) => b.total).fold<int>(1, (a, b) => a > b ? a : b);
    final w = size.width / bars.length;
    for (var i = 0; i < bars.length; i++) {
      final b = bars[i];
      var y = size.height;
      for (final (n, c) in [
        (b.info, Vx.accentLine),
        (b.warn, Vx.warning),
        (b.err, Vx.critical),
        (b.crit, Colors.white),
      ]) {
        if (n == 0) continue;
        final h = (n / top * size.height).clamp(2.0, size.height);
        canvas.drawRect(Rect.fromLTWH(i * w + 0.6, y - h, w - 1.2, h), Paint()..color = c);
        y -= h;
      }
    }
  }

  @override
  bool shouldRepaint(_HistPainter old) => old.bars != bars;
}

class _Patterns extends StatelessWidget {
  final List<LogPattern> patterns;
  final ValueChanged<String> onPick;
  const _Patterns({required this.patterns, required this.onPick});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    return Padding(
      padding: const EdgeInsets.only(top: 12),
      child: Container(
        decoration: BoxDecoration(
          color: Vx.panel,
          borderRadius: BorderRadius.circular(14),
          border: Border.all(color: Vx.border),
        ),
        child: ExpansionTile(
          title: Text(tr('Messages fréquents'), style: t.titleSmall),
          subtitle: Text(
            tr('{0} motifs qui se répètent', [patterns.length]),
            style: t.bodySmall?.copyWith(color: Vx.muted),
          ),
          shape: const Border(),
          childrenPadding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
          children: [
            for (final p in patterns.take(6))
              InkWell(
                onTap: () => onPick(_searchText(p.text)),
                child: Padding(
                  padding: const EdgeInsets.symmetric(vertical: 8),
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Container(
                        width: 3,
                        height: 34,
                        margin: const EdgeInsets.only(right: 10),
                        color: logLevelStyle(logLevelClass(p.level)).bar,
                      ),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              '${p.host} · ${p.source}',
                              style: t.labelMedium?.copyWith(fontWeight: FontWeight.w600),
                            ),
                            Text(
                              p.text,
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                              style: t.bodySmall?.copyWith(fontFamily: _mono, color: Vx.muted),
                            ),
                          ],
                        ),
                      ),
                      Text('×${_fmt(p.count)}', style: t.labelMedium?.copyWith(color: Vx.accentSoft)),
                    ],
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }

  /// Le plus long morceau fixe du motif, entre guillemets : de quoi retrouver ses lignes.
  static String _searchText(String pattern) {
    final parts = pattern.split('*').map((p) => p.trim()).toList()..sort((a, b) => b.length.compareTo(a.length));
    final best = parts.first.replaceAll('"', '');
    return best.contains(' ') ? '"$best"' : best;
  }
}

class _LogRow extends StatelessWidget {
  final LogEntry entry;
  final bool open;
  final VoidCallback onTap;
  final VoidCallback onContext;
  const _LogRow({super.key, required this.entry, required this.open, required this.onTap, required this.onContext});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final e = entry;
    final s = logLevelStyle(e.levelClass);
    return Container(
      decoration: BoxDecoration(
        color: open ? Vx.raised : null,
        border: const Border(top: BorderSide(color: Vx.border)),
      ),
      child: InkWell(
        onTap: onTap,
        child: IntrinsicHeight(
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Container(width: 3, color: s.bar),
              Expanded(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(10, 9, 8, 9),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Container(
                            padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 1),
                            decoration: BoxDecoration(color: s.bg, borderRadius: BorderRadius.circular(6)),
                            child: Text(
                              s.label,
                              style: t.labelSmall?.copyWith(color: s.fg, fontWeight: FontWeight.w700),
                            ),
                          ),
                          const SizedBox(width: 8),
                          if (e.category.isNotEmpty)
                            Padding(
                              padding: const EdgeInsets.only(right: 6),
                              child: Tooltip(
                                message: tr(e.category),
                                child: Icon(logCategoryIcon(e.category), size: 14, color: Vx.muted),
                              ),
                            ),
                          Expanded(
                            child: Text(
                              '${e.host} · ${e.source}',
                              overflow: TextOverflow.ellipsis,
                              style: t.labelMedium?.copyWith(fontWeight: FontWeight.w600),
                            ),
                          ),
                          if (e.count > 1)
                            Padding(
                              padding: const EdgeInsets.only(left: 6),
                              child: Text(
                                '×${e.count}',
                                style: t.labelMedium?.copyWith(color: Vx.accentSoft, fontFamily: _mono),
                              ),
                            ),
                          const SizedBox(width: 8),
                          Text(
                            _time(e.time),
                            style: t.labelSmall?.copyWith(color: Vx.muted, fontFamily: _mono),
                          ),
                        ],
                      ),
                      const SizedBox(height: 5),
                      if (!open)
                        Text(
                          e.message,
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: t.bodySmall?.copyWith(fontFamily: _mono, color: Vx.text, height: 1.35),
                        )
                      else
                        _Details(entry: e, onContext: onContext),
                    ],
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _Details extends StatelessWidget {
  final LogEntry entry;
  final VoidCallback onContext;
  const _Details({required this.entry, required this.onContext});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final e = entry;
    final detail = e.fields['détail'];
    final fields = {...e.fields}..remove('détail');
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        SelectableText(e.message, style: t.bodyMedium?.copyWith(fontFamily: _mono, height: 1.4)),
        if (detail != null) ...[
          const SizedBox(height: 8),
          SelectableText(
            detail,
            style: t.bodySmall?.copyWith(fontFamily: _mono, color: Vx.muted, height: 1.4),
          ),
        ],
        const SizedBox(height: 10),
        if (e.count > 1 && e.first != null) _Field(tr('Répété'), tr('{0} fois depuis {1}', [e.count, _time(e.first!)])),
        for (final f in fields.entries) _Field(f.key[0].toUpperCase() + f.key.substring(1), f.value),
        const SizedBox(height: 8),
        Wrap(
          spacing: 8,
          runSpacing: 4,
          children: [
            FilledButton.tonal(onPressed: onContext, child: Text(tr('Voir le contexte (± 5 min)'))),
            TextButton.icon(
              icon: const Icon(Icons.copy, size: 16),
              label: Text(tr('Copier')),
              onPressed: () {
                Clipboard.setData(ClipboardData(text: '${_time(e.time)} ${e.host} ${e.source}: ${e.message}'));
                ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(tr('Ligne copiée.'))));
              },
            ),
          ],
        ),
      ],
    );
  }
}

class _Field extends StatelessWidget {
  final String k, v;
  const _Field(this.k, this.v);

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 2),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 96,
            child: Text(tr(k), style: t.bodySmall?.copyWith(color: Vx.muted)),
          ),
          Expanded(
            child: Text(v, style: t.bodySmall?.copyWith(fontFamily: _mono)),
          ),
        ],
      ),
    );
  }
}

class _AlertCard extends StatelessWidget {
  final Result result;
  final VoidCallback onTap;
  const _AlertCard({required this.result, required this.onTap});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final crit = result.status == Status.critical;
    final fg = crit ? const Color(0xFFFFB3B3) : Vx.warning;
    return Padding(
      padding: const EdgeInsets.only(top: 10),
      child: Material(
        color: crit ? const Color(0xFF2E1517) : const Color(0xFF2B2210),
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(14),
          side: BorderSide(color: crit ? const Color(0xFF5A2A2E) : const Color(0xFF6B5426)),
        ),
        child: InkWell(
          borderRadius: BorderRadius.circular(14),
          onTap: onTap,
          child: Padding(
            padding: const EdgeInsets.fromLTRB(14, 12, 14, 12),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Icon(result.status.icon, color: result.status.color, size: 22),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        trTarget(result.target),
                        style: t.titleSmall?.copyWith(color: fg, fontWeight: FontWeight.w700),
                      ),
                      const SizedBox(height: 3),
                      Text(result.message, maxLines: 3, overflow: TextOverflow.ellipsis, style: t.bodySmall),
                    ],
                  ),
                ),
                const Icon(Icons.chevron_right, color: Vx.muted),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

String _clock(DateTime d) {
  String two(int v) => v.toString().padLeft(2, '0');
  final now = DateTime.now();
  final hm = isEnglish ? '${two(d.hour)}:${two(d.minute)}' : '${two(d.hour)} h ${two(d.minute)}';
  if (d.year == now.year && d.month == now.month && d.day == now.day) return hm;
  return isEnglish ? '${two(d.month)}/${two(d.day)} $hm' : '${two(d.day)}/${two(d.month)} $hm';
}

/// Résumé : messages à lire, regroupés par catégorie, les plus graves en haut.
class _SummaryView extends StatelessWidget {
  final List<LogPattern> patterns;
  final ValueChanged<LogPattern> onOpen;
  const _SummaryView({required this.patterns, required this.onOpen});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    if (patterns.isEmpty) {
      return Padding(
        padding: const EdgeInsets.symmetric(vertical: 40),
        child: Text(
          tr('Rien à signaler : aucun avertissement ni erreur sur la période.'),
          textAlign: TextAlign.center,
          style: t.bodyMedium?.copyWith(color: Vx.muted),
        ),
      );
    }
    final byCat = <String, List<LogPattern>>{};
    for (final p in patterns) {
      byCat.putIfAbsent(p.category.isEmpty ? 'Autres' : p.category, () => []).add(p);
    }
    int worst(List<LogPattern> l) => l.map((p) => p.level).reduce((a, b) => a < b ? a : b);
    final cats = byCat.keys.toList()
      ..sort((a, b) {
        final w = worst(byCat[a]!).compareTo(worst(byCat[b]!));
        return w != 0 ? w : byCat[b]!.length.compareTo(byCat[a]!.length);
      });
    return Column(
      key: const Key('logs-summary'),
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (final c in cats) ...[
          Padding(
            padding: const EdgeInsets.only(top: 14, bottom: 4),
            child: Row(
              children: [
                Icon(logCategoryIcon(c), size: 18, color: Vx.accentSoft),
                const SizedBox(width: 8),
                Text(tr(c), style: t.titleSmall),
                const SizedBox(width: 6),
                Text('${byCat[c]!.length}', style: t.labelMedium?.copyWith(color: Vx.muted)),
              ],
            ),
          ),
          for (final p in byCat[c]!)
            InkWell(
              onTap: () => onOpen(p),
              child: Container(
                decoration: const BoxDecoration(
                  border: Border(top: BorderSide(color: Vx.border)),
                ),
                padding: const EdgeInsets.symmetric(vertical: 8),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Container(
                      width: 3,
                      height: 40,
                      margin: const EdgeInsets.only(right: 10),
                      color: logLevelStyle(logLevelClass(p.level)).bar,
                    ),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            p.example,
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                            style: t.bodySmall?.copyWith(fontFamily: _mono, color: Vx.text),
                          ),
                          const SizedBox(height: 2),
                          Text(
                            [
                              '${p.host} · ${p.source}',
                              if (p.count > 1 && p.first != null && p.last != null)
                                tr('de {0} à {1}', [_clock(p.first!), _clock(p.last!)])
                              else if (p.last != null)
                                _clock(p.last!),
                            ].join(' · '),
                            style: t.labelSmall?.copyWith(color: Vx.muted),
                          ),
                        ],
                      ),
                    ),
                    if (p.count > 1)
                      Padding(
                        padding: const EdgeInsets.only(left: 8),
                        child: Text('×${_fmt(p.count)}', style: t.labelMedium?.copyWith(color: Vx.accentSoft)),
                      ),
                  ],
                ),
              ),
            ),
        ],
      ],
    );
  }
}

/// Par équipement : une ligne par machine, avec ses erreurs et avertissements.
class _HostsView extends StatelessWidget {
  final List<(String, int)> hosts;
  final List<LogPattern> summary;
  final ValueChanged<String> onOpen;
  const _HostsView({required this.hosts, required this.summary, required this.onOpen});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final err = <String, int>{}, warn = <String, int>{};
    for (final p in summary) {
      final m = p.level <= 3 ? err : warn;
      m[p.host] = (m[p.host] ?? 0) + p.count;
    }
    final list = [...hosts]
      ..sort((a, b) {
        final e = (err[b.$1] ?? 0).compareTo(err[a.$1] ?? 0);
        if (e != 0) return e;
        final w = (warn[b.$1] ?? 0).compareTo(warn[a.$1] ?? 0);
        return w != 0 ? w : b.$2.compareTo(a.$2);
      });
    if (list.isEmpty) {
      return Padding(
        padding: const EdgeInsets.symmetric(vertical: 40),
        child: Text(tr('Aucun journal reçu sur la période.'), textAlign: TextAlign.center, style: t.bodyMedium),
      );
    }
    return Column(
      key: const Key('logs-hosts'),
      children: [
        for (final (h, n) in list)
          Card(
            child: ListTile(
              title: Text(h, style: const TextStyle(fontWeight: FontWeight.w600)),
              subtitle: Text(
                [
                  if ((err[h] ?? 0) > 0) '${_fmt(err[h]!)} erreur${err[h]! > 1 ? 's' : ''}',
                  if ((warn[h] ?? 0) > 0) '${_fmt(warn[h]!)} avertissement${warn[h]! > 1 ? 's' : ''}',
                  '${_fmt(n)} ligne${n > 1 ? 's' : ''}',
                ].join(' · '),
              ),
              leading: StatusDot(
                (err[h] ?? 0) > 0
                    ? Status.critical
                    : (warn[h] ?? 0) > 0
                    ? Status.warning
                    : Status.ok,
              ),
              trailing: const Icon(Icons.chevron_right),
              onTap: () => onOpen(h),
            ),
          ),
      ],
    );
  }
}
