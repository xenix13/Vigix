import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';

/// Vue d'ensemble d'un site : état global, problèmes, machines, appareils.
class DashboardView extends StatefulWidget {
  final Site site;
  const DashboardView({super.key, required this.site});

  @override
  State<DashboardView> createState() => _DashboardViewState();
}

class _DashboardViewState extends State<DashboardView> {
  SiteStatus? _status;
  Object? _error;
  bool _loading = true;
  Timer? _timer;
  DateTime? _fetchedAt;

  @override
  void initState() {
    super.initState();
    _refresh();
    _timer = Timer.periodic(const Duration(seconds: 30), (_) => _refresh());
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  Future<void> _refresh() async {
    try {
      final s = await VigixApi(widget.site).status();
      if (!mounted) return;
      setState(() {
        _status = s;
        _error = null;
        _loading = false;
        _fetchedAt = DateTime.now();
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = e;
        _loading = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_loading) return const Center(child: CircularProgressIndicator());
    final status = _status;
    if (status == null) return _ErrorView(error: _error, onRetry: _refresh);

    final problems = status.results.where((r) => r.status != Status.ok && r.check != 'agent').toList()
      ..sort((a, b) => b.status.severity.compareTo(a.status.severity));
    final devices = status.results.where((r) => r.check == 'cible').toList()
      ..sort((a, b) => b.status.severity.compareTo(a.status.severity));
    final machines = _groupByMachine(status);

    return RefreshIndicator(
      onRefresh: _refresh,
      child: ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
        children: [
          if (_error != null) _StaleBanner(error: _error!),
          _Summary(status: status, fetchedAt: _fetchedAt, problems: problems.length),
          if (problems.isNotEmpty) ...[
            const _SectionTitle('À traiter'),
            for (final r in problems) _ResultTile(result: r, hubHost: status.host, showMachine: true, boxed: true),
          ],
          const _SectionTitle('Machines'),
          for (final m in machines) _MachineCard(machine: m),
          if (devices.isNotEmpty) ...[
            _SectionTitle(
              'Appareils du réseau',
              trailing: '${devices.where((d) => d.status == Status.ok).length}/${devices.length} en ligne',
            ),
            Card(
              child: Column(
                children: [for (final d in devices) _ResultTile(result: d, hubHost: status.host)],
              ),
            ),
          ],
        ],
      ),
    );
  }

  List<_Machine> _groupByMachine(SiteStatus s) {
    final map = <String, _Machine>{};
    for (final r in s.results) {
      if (r.check == 'cible') continue;
      final host = r.agentOr(s.host);
      final m = map.putIfAbsent(host, () => _Machine(host, isHub: host == s.host));
      if (r.check == 'agent') {
        m.link = r;
      } else {
        m.results.add(r);
      }
    }
    final list = map.values.toList()
      ..sort((a, b) => a.isHub != b.isHub ? (a.isHub ? -1 : 1) : a.host.compareTo(b.host));
    return list;
  }
}

class _Machine {
  final String host;
  final bool isHub;
  final List<Result> results = [];
  Result? link; // état de la liaison hub → agent
  _Machine(this.host, {required this.isHub});

  Status get worst {
    var w = link?.status == Status.critical ? Status.critical : Status.ok;
    for (final r in results) {
      if (r.status.severity > w.severity) w = r.status;
    }
    return w;
  }
}

class _Summary extends StatelessWidget {
  final SiteStatus status;
  final DateTime? fetchedAt;
  final int problems;
  const _Summary({required this.status, required this.fetchedAt, required this.problems});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final worst = status.worst;
    final crit = status.count(Status.critical), warn = status.count(Status.warning);
    final headline = switch (worst) {
      Status.ok => 'Tout fonctionne',
      Status.critical => crit == 1 ? '1 problème critique' : '$crit problèmes critiques',
      Status.warning => warn == 1 ? '1 point d\'attention' : '$warn points d\'attention',
      Status.unknown => 'État partiellement inconnu',
    };
    return Card(
      color: Color.alphaBlend(worst.color.withValues(alpha: 0.12), Theme.of(context).colorScheme.surface),
      child: Padding(
        padding: const EdgeInsets.all(20),
        child: Row(
          children: [
            Icon(worst.icon, color: worst.color, size: 44),
            const SizedBox(width: 16),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(headline, style: t.titleLarge?.copyWith(fontWeight: FontWeight.w700)),
                  const SizedBox(height: 6),
                  Wrap(
                    spacing: 12,
                    runSpacing: 4,
                    children: [
                      _Count(Status.ok, status.count(Status.ok)),
                      _Count(Status.warning, warn),
                      _Count(Status.critical, crit),
                    ],
                  ),
                  const SizedBox(height: 6),
                  Text(_ago(status.collectedAt ?? fetchedAt), style: t.bodySmall),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  static String _ago(DateTime? d) {
    if (d == null) return '';
    final s = DateTime.now().difference(d).inSeconds;
    if (s < 60) return 'Mis à jour à l\'instant';
    if (s < 3600) return 'Mis à jour il y a ${s ~/ 60} min';
    return 'Mis à jour à ${d.hour.toString().padLeft(2, '0')}:${d.minute.toString().padLeft(2, '0')}';
  }
}

class _Count extends StatelessWidget {
  final Status status;
  final int n;
  const _Count(this.status, this.n);

  @override
  Widget build(BuildContext context) => Row(
    mainAxisSize: MainAxisSize.min,
    children: [
      Container(
        width: 10,
        height: 10,
        decoration: BoxDecoration(color: status.color, shape: BoxShape.circle),
      ),
      const SizedBox(width: 6),
      Text('$n ${status.label.toLowerCase()}${n > 1 && status == Status.critical ? 's' : ''}'),
    ],
  );
}

class _SectionTitle extends StatelessWidget {
  final String text;
  final String? trailing;
  const _SectionTitle(this.text, {this.trailing});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    return Padding(
      padding: const EdgeInsets.fromLTRB(4, 24, 4, 10),
      child: Row(
        children: [
          Expanded(
            child: Text(text, style: t.titleMedium?.copyWith(fontWeight: FontWeight.w600)),
          ),
          if (trailing != null) Text(trailing!, style: t.bodySmall),
        ],
      ),
    );
  }
}

/// Nom lisible de chaque module.
String moduleName(String check) => switch (check) {
  'resources' => 'Ressources',
  'docker' => 'Conteneurs Docker',
  'proxmox' => 'Proxmox',
  'smart' => 'Santé des disques',
  'mises à jour' => 'Mises à jour',
  'services' => 'Services Windows',
  'cible' => 'Appareils',
  _ => check,
};

class _MachineCard extends StatelessWidget {
  final _Machine machine;
  const _MachineCard({required this.machine});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final worst = machine.worst;
    final issues = machine.results.where((r) => r.status != Status.ok).length;
    final byModule = <String, List<Result>>{};
    for (final r in machine.results) {
      byModule.putIfAbsent(r.check, () => []).add(r);
    }
    final linkDown = machine.link?.status == Status.critical;
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Card(
        clipBehavior: Clip.antiAlias,
        child: ExpansionTile(
          shape: const Border(),
          leading: Icon(machine.isHub ? Icons.hub_outlined : Icons.dns_outlined, color: worst.color),
          title: Text(machine.host, style: t.titleMedium),
          subtitle: Text(
            linkDown
                ? machine.link!.message
                : '${machine.results.length} mesures · ${issues == 0 ? 'tout est normal' : '$issues à surveiller'}${machine.isHub ? ' · hub' : ''}',
          ),
          children: [
            for (final e in byModule.entries) ...[
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
                child: Align(
                  alignment: Alignment.centerLeft,
                  child: Text(moduleName(e.key), style: t.labelLarge),
                ),
              ),
              for (final r in e.value) _ResultTile(result: r, hubHost: machine.host),
            ],
            const SizedBox(height: 8),
          ],
        ),
      ),
    );
  }
}

class _ResultTile extends StatelessWidget {
  final Result result;
  final String hubHost;
  final bool showMachine;
  final bool boxed;
  const _ResultTile({required this.result, required this.hubHost, this.showMachine = false, this.boxed = false});

  @override
  Widget build(BuildContext context) {
    final tile = ListTile(
      dense: !boxed,
      leading: Icon(result.status.icon, color: result.status.color),
      title: Text(result.shortTarget),
      subtitle: Text(
        showMachine
            ? '${result.check == 'cible' ? 'Appareil du réseau' : result.agentOr(hubHost)} · ${result.message}'
            : result.message,
      ),
    );
    if (!boxed) return tile;
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: Card(child: tile),
    );
  }
}

class _ErrorView extends StatelessWidget {
  final Object? error;
  final VoidCallback onRetry;
  const _ErrorView({required this.error, required this.onRetry});

  @override
  Widget build(BuildContext context) => Center(
    child: Padding(
      padding: const EdgeInsets.all(32),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(Icons.cloud_off, size: 48, color: Theme.of(context).colorScheme.error),
          const SizedBox(height: 16),
          Text('Impossible de joindre le site', style: Theme.of(context).textTheme.titleMedium),
          const SizedBox(height: 8),
          Text('$error', textAlign: TextAlign.center),
          const SizedBox(height: 8),
          const Text('Hors du réseau local ? Connecte-toi d\'abord au VPN du site.', textAlign: TextAlign.center),
          const SizedBox(height: 20),
          FilledButton.tonal(onPressed: onRetry, child: const Text('Réessayer')),
        ],
      ),
    ),
  );
}

class _StaleBanner extends StatelessWidget {
  final Object error;
  const _StaleBanner({required this.error});

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(bottom: 10),
    child: Card(
      color: Theme.of(context).colorScheme.errorContainer,
      child: ListTile(
        leading: const Icon(Icons.sync_problem),
        title: const Text('Dernières données connues'),
        subtitle: Text('$error'),
      ),
    ),
  );
}
