import 'package:material_ui/material_ui.dart';

import 'security.dart';

import '../api.dart';
import '../models.dart';
import 'history.dart';
import '../site_controller.dart';
import '../widgets/charts.dart';
import '../widgets/common.dart';
import '../widgets/item_sheet.dart';
import 'machines.dart';
import '../i18n.dart';

/// Accueil : état global, problèmes à traiter, aperçu des machines et des appareils.
class DashboardView extends StatelessWidget {
  final SiteController ctrl;

  /// Ouvre un onglet : 1 hôtes, 3 appareils, 4 sécurité, 5 journaux.
  final ValueChanged<int> onOpenTab;
  const DashboardView({super.key, required this.ctrl, required this.onOpenTab});

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: ctrl,
      builder: (context, _) {
        final wait = loadingOrError(ctrl.loading, ctrl.status, ctrl.error, ctrl.refresh);
        if (wait != null) return wait;
        final status = ctrl.status!;
        final problems = ctrl.problems;
        final devices = ctrl.devices;
        final online = devices.where((d) => d.status == Status.ok).length;
        final machines = ctrl.machines;
        final pinned = ctrl.pinned;
        final silent = (status.results).where((r) => r.muted && r.status != Status.ok).length;
        bool show(String s) => ctrl.sectionVisible(s);

        return RefreshIndicator(
          onRefresh: ctrl.refresh,
          child: ListView(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
            children: [
              if (ctrl.error != null) StaleBanner(error: ctrl.error!),
              _Summary(status: status, fetchedAt: ctrl.fetchedAt),
              // Diagnostic : seulement les éléments surveillés (alertes activées dans leur fiche).
              if (status.results.any(
                (r) => r.status == Status.critical && !r.muted && const {'cible', 'agent'}.contains(r.check),
              ))
                _Diagnostic(ctrl: ctrl, stamp: ctrl.fetchedAt),
              if (show('indicateurs')) ...[
                const SizedBox(height: 12),
                Row(
                  children: [
                    Expanded(
                      child: _Kpi(
                        icon: Icons.dns_outlined,
                        label: tr('Hôtes'),
                        value: '${machines.length}',
                        sub: machines.every((m) => m.worst == Status.ok)
                            ? tr('toutes OK')
                            : tr('{0} à surveiller', [machines.where((m) => m.worst != Status.ok).length]),
                        onTap: () => onOpenTab(1),
                      ),
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: _Kpi(
                        icon: Icons.router_outlined,
                        label: tr('Appareils'),
                        value: devices.isEmpty ? '–' : '$online/${devices.length}',
                        sub: devices.isEmpty ? tr('aucun surveillé') : tr('en ligne'),
                        onTap: () => onOpenTab(3),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 12),
                Row(
                  children: [
                    Expanded(
                      child: Builder(
                        builder: (_) {
                          final sec = securityIssues(status.results);
                          final arrivals = newDeviceCount(status.results);
                          final kind = status.results.any((r) => r.check == 'protect');
                          return _Kpi(
                            icon: Icons.shield_outlined,
                            label: tr('Sécurité'),
                            value: !kind ? '–' : (sec.isEmpty ? 'OK' : '${sec.length}'),
                            sub: !kind
                                ? tr('non surveillée')
                                : sec.isEmpty
                                ? (arrivals == 0
                                      ? tr('rien à signaler')
                                      : arrivals == 1
                                      ? tr('1 nouvel appareil')
                                      : tr('{0} nouveaux appareils', [arrivals]))
                                : sec.length == 1
                                ? tr('point à vérifier')
                                : tr('points à vérifier'),
                            alert: sec.isEmpty ? null : sec.first.status,
                            onTap: () => onOpenTab(4),
                          );
                        },
                      ),
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Builder(
                        builder: (_) {
                          final logs = logIssues(status.results);
                          return _Kpi(
                            icon: Icons.receipt_long_outlined,
                            label: tr('Journaux'),
                            value: logs.isEmpty ? 'OK' : '${logs.length}',
                            sub: logs.isEmpty
                                ? tr('aucune alerte')
                                : (logs.length == 1 ? tr('alerte en cours') : tr('alertes en cours')),
                            alert: logs.isEmpty ? null : logs.first.status,
                            onTap: () => onOpenTab(5),
                          );
                        },
                      ),
                    ),
                  ],
                ),
              ],
              if (show('epingles') && pinned.isNotEmpty) ...[
                SectionTitle(tr('Épinglés')),
                LayoutBuilder(
                  builder: (context, c) {
                    final w = (c.maxWidth - 12) / 2;
                    return Wrap(
                      spacing: 12,
                      runSpacing: 12,
                      children: [
                        for (final r in pinned)
                          SizedBox(
                            width: w,
                            child: _PinCard(result: r, ctrl: ctrl),
                          ),
                      ],
                    );
                  },
                ),
              ],
              if (show('a_traiter') && (problems.isNotEmpty || silent > 0)) ...[
                SectionTitle(tr('À traiter'), trailing: problems.isEmpty ? null : '${problems.length}'),
                for (final r in problems)
                  ResultTile(
                    result: r,
                    hubHost: status.host,
                    showMachine: true,
                    boxed: true,
                    onTap: () => showItemSheet(context, ctrl, r),
                  ),
                if (problems.isEmpty)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 4),
                    child: Text(tr('Rien à traiter.'), style: Theme.of(context).textTheme.bodyMedium),
                  ),
                if (silent > 0)
                  Padding(
                    padding: const EdgeInsets.fromLTRB(4, 4, 4, 0),
                    child: Text(
                      silent == 1
                          ? tr('1 élément sans alerte est hors service (visible dans Machines ou Appareils).')
                          : tr('{0} éléments sans alerte sont hors service (visibles dans Machines ou Appareils).', [
                              silent,
                            ]),
                      style: Theme.of(context).textTheme.bodySmall,
                    ),
                  ),
              ],
              if (show('historique')) HistoryPreview(api: ctrl.api, stamp: ctrl.fetchedAt),
              if (show('machines')) ...[
                SectionTitle(tr('Hôtes'), trailing: tr('dernière heure')),
                for (final m in machines) MachineCard(machine: m, ctrl: ctrl),
              ],
            ],
          ),
        );
      },
    );
  }
}

class _Summary extends StatelessWidget {
  final SiteStatus status;
  final DateTime? fetchedAt;
  const _Summary({required this.status, required this.fetchedAt});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final worst = status.worst;
    final crit = status.count(Status.critical), warn = status.count(Status.warning);
    final headline = switch (worst) {
      Status.ok => tr('Tout fonctionne'),
      Status.critical => crit == 1 ? tr('1 problème critique') : tr('{0} problèmes critiques', [crit]),
      Status.warning => warn == 1 ? tr('1 point d\'attention') : tr('{0} points d\'attention', [warn]),
      Status.unknown => tr('État partiellement inconnu'),
    };
    return Card(
      color: Color.alphaBlend(worst.color.withValues(alpha: 0.12), Theme.of(context).colorScheme.surface),
      child: Padding(
        padding: const EdgeInsets.all(20),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(worst.icon, color: worst.color, size: 40),
                const SizedBox(width: 14),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(headline, style: t.titleLarge?.copyWith(fontWeight: FontWeight.w700)),
                      Text(_ago(status.collectedAt ?? fetchedAt), style: t.bodySmall),
                    ],
                  ),
                ),
              ],
            ),
            const SizedBox(height: 16),
            // Barre de répartition des mesures par état.
            ClipRRect(
              borderRadius: BorderRadius.circular(6),
              child: SizedBox(
                height: 10,
                child: Row(
                  children: [
                    for (final s in [Status.ok, Status.warning, Status.critical, Status.unknown])
                      if (status.count(s) > 0)
                        Expanded(
                          flex: status.count(s),
                          child: Container(color: s.color),
                        ),
                  ],
                ),
              ),
            ),
            const SizedBox(height: 10),
            Wrap(
              spacing: 16,
              runSpacing: 4,
              children: [
                _Count(Status.ok, status.count(Status.ok)),
                _Count(Status.warning, warn),
                _Count(Status.critical, crit),
                Text('${status.results.length} mesures', style: t.bodySmall),
              ],
            ),
          ],
        ),
      ),
    );
  }

  static String _ago(DateTime? d) {
    if (d == null) return '';
    final s = DateTime.now().difference(d).inSeconds;
    if (s < 60) return tr('Mis à jour à l\'instant');
    if (s < 3600) return tr('Mis à jour il y a {0} min', [s ~/ 60]);
    return tr('Mis à jour à {0}:{1}', [d.hour.toString().padLeft(2, '0'), d.minute.toString().padLeft(2, '0')]);
  }
}

/// Carte d'un élément épinglé : valeur actuelle et courbe de la dernière heure.
class _PinCard extends StatelessWidget {
  final Result result;
  final SiteController ctrl;
  const _PinCard({required this.result, required this.ctrl});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final r = result;
    final agentKey = r.labels['agent'] ?? '-';
    final series = ctrl.recentSeries(r.check == 'cible' ? '-' : agentKey, r.check, r.shortTarget);
    final color = r.value != null ? levelColor(context, r.value, r.unit) : r.status.color;
    final origin = r.check == 'cible' ? tr('Appareil') : r.agentOr(ctrl.status?.host ?? '');
    return Card(
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: () => showItemSheet(context, ctrl, r),
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  StatusDot(r.status, size: 8),
                  const SizedBox(width: 6),
                  Expanded(
                    child: Text(origin, style: t.labelSmall, overflow: TextOverflow.ellipsis),
                  ),
                ],
              ),
              const SizedBox(height: 4),
              Text(r.shortTarget, style: t.titleSmall, maxLines: 1, overflow: TextOverflow.ellipsis),
              const SizedBox(height: 6),
              Text(
                r.value != null ? formatValue(r.value!, r.unit) : r.status.label,
                style: t.headlineSmall?.copyWith(color: color, fontWeight: FontWeight.w700),
              ),
              const SizedBox(height: 6),
              SizedBox(
                height: 28,
                width: double.infinity,
                child: (series?.points.length ?? 0) >= 2
                    ? Sparkline(points: series!.points, color: color, max: r.unit == '%' ? 100 : null)
                    : Text(r.message, style: t.bodySmall, maxLines: 2, overflow: TextOverflow.ellipsis),
              ),
            ],
          ),
        ),
      ),
    );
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
      StatusDot(status),
      const SizedBox(width: 6),
      Text('$n ${status.label.toLowerCase()}${n > 1 && status == Status.critical ? 's' : ''}'),
    ],
  );
}

class _Kpi extends StatelessWidget {
  final IconData icon;
  final String label;
  final String value;
  final String sub;
  final VoidCallback onTap;
  final Status? alert; // valeur colorée selon la gravité
  const _Kpi({
    required this.icon,
    required this.label,
    required this.value,
    required this.sub,
    required this.onTap,
    this.alert,
  });

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    return Card(
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Icon(icon, size: 18, color: Theme.of(context).colorScheme.primary),
                  const SizedBox(width: 8),
                  Flexible(
                    child: Text(label, style: t.labelLarge, overflow: TextOverflow.ellipsis),
                  ),
                ],
              ),
              const SizedBox(height: 10),
              Text(
                value,
                style: t.headlineSmall?.copyWith(fontWeight: FontWeight.w700, color: alert?.color),
              ),
              Text(sub, style: t.bodySmall, maxLines: 1, overflow: TextOverflow.ellipsis),
            ],
          ),
        ),
      ),
    );
  }
}

/// Cause probable des pannes en cours, en une phrase par panne (offres payantes).
class _Diagnostic extends StatefulWidget {
  final SiteController ctrl;
  final DateTime? stamp; // relu à chaque actualisation
  const _Diagnostic({required this.ctrl, this.stamp});

  @override
  State<_Diagnostic> createState() => _DiagnosticState();
}

class _DiagnosticState extends State<_Diagnostic> {
  List<Incident> _list = const [];
  bool _locked = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void didUpdateWidget(_Diagnostic old) {
    super.didUpdateWidget(old);
    if (old.stamp != widget.stamp) _load();
  }

  Future<void> _load() async {
    try {
      final l = await widget.ctrl.api.diagnostic();
      if (mounted) {
        setState(() {
          _list = l;
          _locked = false;
        });
      }
    } on LockedFeature {
      if (mounted) {
        setState(() {
          _list = const [];
          _locked = true;
        });
      }
    } catch (_) {
      // agent plus ancien ou injoignable : rien à afficher
    }
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    if (_locked) {
      return Padding(
        padding: const EdgeInsets.only(top: 12),
        child: Text(
          tr('💡 Le diagnostic des pannes (cause probable en une phrase) est inclus dans les offres payantes.'),
          style: TextStyle(color: scheme.onSurfaceVariant, fontSize: 13),
        ),
      );
    }
    // Les causes d'abord ; les appareils tombés à cause d'elles sont déjà comptés.
    final shown = _list.where((i) => i.cause.isEmpty).toList();
    if (shown.isEmpty) return const SizedBox.shrink();
    return Padding(
      padding: const EdgeInsets.only(top: 12),
      child: Card(
        key: const Key('diagnostic'),
        color: scheme.errorContainer,
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Icon(Icons.lightbulb_outline, color: scheme.onErrorContainer, size: 20),
                  const SizedBox(width: 8),
                  Text(
                    tr('Diagnostic'),
                    style: TextStyle(fontWeight: FontWeight.w600, color: scheme.onErrorContainer),
                  ),
                ],
              ),
              for (final i in shown)
                Padding(
                  padding: const EdgeInsets.only(top: 8),
                  child: Text(i.text, style: TextStyle(color: scheme.onErrorContainer)),
                ),
            ],
          ),
        ),
      ),
    );
  }
}
