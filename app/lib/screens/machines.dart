import 'logs.dart';

import 'package:material_ui/material_ui.dart';

import '../models.dart';
import '../site_controller.dart';
import '../widgets/charts.dart';
import '../widgets/common.dart';
import '../widgets/item_sheet.dart';
import '../i18n.dart';

/// Onglet Machines : le hub et chaque agent, avec CPU / RAM de la dernière heure.
class MachinesView extends StatelessWidget {
  final SiteController ctrl;
  const MachinesView({super.key, required this.ctrl});

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: ctrl,
    builder: (context, _) {
      final wait = loadingOrError(ctrl.loading, ctrl.status, ctrl.error, ctrl.refresh);
      if (wait != null) return wait;
      final machines = ctrl.machines;
      return RefreshIndicator(
        onRefresh: ctrl.refresh,
        child: ListView(
          padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
          children: [for (final m in machines) MachineCard(machine: m, ctrl: ctrl)],
        ),
      );
    },
  );
}

/// Carte d'une machine : état, rôle, jauges CPU / RAM avec mini-courbes.
class MachineCard extends StatelessWidget {
  final Machine machine;
  final SiteController ctrl;
  const MachineCard({super.key, required this.machine, required this.ctrl});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final worst = machine.worst;
    final linkDown = machine.link?.status == Status.critical;
    final cpu = ctrl.recentSeries(machine.historyKey, 'resources', 'cpu');
    final ram = ctrl.recentSeries(machine.historyKey, 'resources', 'ram');
    final roles = [if (machine.isHub) 'Hub', ...machine.roles];
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Card(
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: () => Navigator.of(context).push(
            MaterialPageRoute(
              builder: (_) => MachineScreen(machine: machine, ctrl: ctrl),
            ),
          ),
          child: Padding(
            padding: const EdgeInsets.all(16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Icon(machine.isHub ? Icons.hub_outlined : Icons.dns_outlined, color: worst.color),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(machine.host, style: t.titleMedium?.copyWith(fontWeight: FontWeight.w600)),
                          Text(
                            linkDown
                                ? machine.link!.message
                                : machine.issues == 0
                                ? tr('Tout est normal')
                                : tr('{0} élément(s) à surveiller', [machine.issues]),
                            style: t.bodySmall?.copyWith(color: worst == Status.ok ? null : worst.color),
                          ),
                        ],
                      ),
                    ),
                    const Icon(Icons.chevron_right),
                  ],
                ),
                if (roles.isNotEmpty) ...[
                  const SizedBox(height: 10),
                  Wrap(
                    spacing: 6,
                    runSpacing: 6,
                    children: [
                      for (final r in roles)
                        Container(
                          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
                          decoration: BoxDecoration(
                            color: Theme.of(context).colorScheme.secondaryContainer,
                            borderRadius: BorderRadius.circular(6),
                          ),
                          child: Text(r, style: t.labelSmall),
                        ),
                    ],
                  ),
                ],
                if (!linkDown && (machine.resource('cpu') != null || machine.resource('ram') != null)) ...[
                  const SizedBox(height: 14),
                  Row(
                    children: [
                      Expanded(
                        child: MiniGauge(label: 'CPU', value: machine.resource('cpu'), history: cpu?.points ?? []),
                      ),
                      const SizedBox(width: 20),
                      Expanded(
                        child: MiniGauge(label: 'RAM', value: machine.resource('ram'), history: ram?.points ?? []),
                      ),
                    ],
                  ),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// Fiche d'une machine : onglets Graphiques et État.
class MachineScreen extends StatelessWidget {
  final Machine machine;
  final SiteController ctrl;
  const MachineScreen({super.key, required this.machine, required this.ctrl});

  @override
  Widget build(BuildContext context) {
    return DefaultTabController(
      length: 2,
      child: Scaffold(
        appBar: AppBar(
          title: Text(machine.host),
          actions: [
            IconButton(
              tooltip: tr('Journaux de {0}', [machine.host]),
              icon: const Icon(Icons.receipt_long_outlined),
              onPressed: () => Navigator.of(context).push(
                MaterialPageRoute(
                  builder: (_) => LogsScreen(site: ctrl.site, host: machine.host),
                ),
              ),
            ),
          ],
          bottom: TabBar(
            tabs: [
              Tab(icon: Icon(Icons.show_chart), text: tr('Graphiques')),
              Tab(icon: Icon(Icons.fact_check_outlined), text: tr('État')),
            ],
          ),
        ),
        body: TabBarView(
          children: [
            _Charts(machine: machine, ctrl: ctrl),
            ListenableBuilder(
              listenable: ctrl,
              builder: (context, _) {
                // Machine relue depuis la dernière collecte (alertes coupées entre-temps).
                final fresh = ctrl.machines.where((m) => m.host == machine.host).firstOrNull ?? machine;
                return _Details(machine: fresh, hubHost: ctrl.status?.host ?? '', ctrl: ctrl);
              },
            ),
          ],
        ),
      ),
    );
  }
}

class _Charts extends StatefulWidget {
  final Machine machine;
  final SiteController ctrl;
  const _Charts({required this.machine, required this.ctrl});

  @override
  State<_Charts> createState() => _ChartsState();
}

class _ChartsState extends State<_Charts> with AutomaticKeepAliveClientMixin {
  int _hours = 1;
  Future<List<HistorySeries>>? _future;

  @override
  bool get wantKeepAlive => true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  void _load() => setState(() {
    _future = widget.ctrl.api.history(agent: widget.machine.historyKey, hours: _hours, points: 180);
  });

  String _title(HistorySeries s) {
    final name = s.shortTarget;
    return switch ((s.check, name)) {
      ('resources', 'cpu') => tr('Processeur'),
      ('resources', 'ram') => tr('Mémoire'),
      ('resources', _) => name[0].toUpperCase() + name.substring(1),
      ('smart', _) => tr('Température · {0}', [name]),
      ('vigix', 'processeur') => tr('Agent Vigix · processeur (% d\'un cœur)'),
      ('vigix', _) => tr('Agent Vigix · mémoire (Mo)'),
      _ => name,
    };
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 16, 16, 8),
          child: SegmentedButton<int>(
            segments: const [
              ButtonSegment(value: 1, label: Text('1 h')),
              ButtonSegment(value: 6, label: Text('6 h')),
              ButtonSegment(value: 24, label: Text('24 h')),
            ],
            selected: {_hours},
            onSelectionChanged: (s) {
              _hours = s.first;
              _load();
            },
          ),
        ),
        Expanded(
          child: FutureBuilder<List<HistorySeries>>(
            future: _future,
            builder: (context, snap) {
              if (snap.connectionState != ConnectionState.done) {
                return const Center(child: CircularProgressIndicator());
              }
              if (snap.hasError) return Center(child: Text('${snap.error}'));
              final series = snap.data ?? [];
              if (series.isEmpty) {
                return Center(
                  child: Padding(
                    padding: EdgeInsets.all(32),
                    child: Text(
                      tr('Pas encore d\'historique pour cette machine : il se remplit dès que l\'agent tourne.'),
                      textAlign: TextAlign.center,
                    ),
                  ),
                );
              }
              return RefreshIndicator(
                onRefresh: () async => _load(),
                child: ListView(
                  padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
                  children: [
                    for (final s in series)
                      Padding(
                        padding: const EdgeInsets.only(bottom: 12),
                        child: ChartCard(series: s, title: _title(s)),
                      ),
                  ],
                ),
              );
            },
          ),
        ),
      ],
    );
  }
}

class _Details extends StatelessWidget {
  final Machine machine;
  final String hubHost;
  final SiteController ctrl;
  const _Details({required this.machine, required this.hubHost, required this.ctrl});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final byModule = <String, List<Result>>{};
    for (final r in machine.results) {
      byModule.putIfAbsent(r.check, () => []).add(r);
    }
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
      children: [
        if (machine.link?.status == Status.critical) ResultTile(result: machine.link!, hubHost: hubHost, boxed: true),
        Padding(
          padding: const EdgeInsets.fromLTRB(4, 8, 4, 0),
          child: Text(
            tr('Appuie sur un élément pour couper ses alertes ou l\'épingler sur l\'accueil.'),
            style: t.bodySmall,
          ),
        ),
        for (final e in byModule.entries) ...[
          Padding(
            padding: const EdgeInsets.fromLTRB(4, 16, 4, 8),
            child: Row(
              children: [
                Icon(moduleIcon(e.key), size: 18),
                const SizedBox(width: 8),
                Expanded(child: Text(moduleName(e.key), style: t.titleSmall)),
                for (final s in [Status.critical, Status.warning])
                  if (e.value.any((r) => r.status == s))
                    Padding(padding: const EdgeInsets.only(left: 6), child: StatusDot(s)),
              ],
            ),
          ),
          Card(
            child: Column(
              children: [
                for (final r in (e.value..sort((a, b) => b.status.severity.compareTo(a.status.severity))))
                  ResultTile(result: r, hubHost: hubHost, onTap: () => showItemSheet(context, ctrl, r)),
              ],
            ),
          ),
        ],
      ],
    );
  }
}
