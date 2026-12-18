import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';
import '../widgets/common.dart';
import '../i18n.dart';

/// Contrôle approfondi des sauvegardes (offre Entreprise) : âge du dernier point
/// valide, points gardés, anomalies et 90 jours d'historique par VM ou tâche.
class BackupsScreen extends StatefulWidget {
  final VigixApi api;
  const BackupsScreen({super.key, required this.api});

  @override
  State<BackupsScreen> createState() => _BackupsScreenState();
}

class _BackupsScreenState extends State<BackupsScreen> {
  late Future<BackupsView> _future = widget.api.backups();

  Future<void> _reload() async {
    setState(() => _future = widget.api.backups());
    await _future.catchError((_) => const BackupsView());
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: Text(tr('Sauvegardes'))),
    body: FutureBuilder<BackupsView>(
      future: _future,
      builder: (context, snap) {
        if (snap.hasError) return ErrorView(error: snap.error, onRetry: _reload);
        if (!snap.hasData) return const Center(child: CircularProgressIndicator());
        final v = snap.data!;
        if (v.items.isEmpty && v.errors.isEmpty) {
          return Center(
            child: Padding(
              padding: EdgeInsets.all(32),
              child: Text(
                tr(
                  'Aucune sauvegarde trouvée.\n\nLe contrôle lit les sauvegardes Proxmox (jeton PVEAuditor) et Hyper Backup sur un Synology où tourne un agent.',
                ),
                textAlign: TextAlign.center,
              ),
            ),
          );
        }
        final bad = v.items.where((i) => i.status != Status.ok).length;
        return RefreshIndicator(
          onRefresh: _reload,
          child: ListView(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
            children: [
              Text(
                bad == 0
                    ? tr('Les {0} sauvegardes sont à jour.', [v.items.length])
                    : tr('{0} sauvegarde{1} sur {2} à vérifier.', [bad, bad > 1 ? 's' : '', v.items.length]),
                style: Theme.of(context).textTheme.titleMedium,
              ),
              for (final e in v.errors.entries)
                Padding(padding: const EdgeInsets.only(top: 8), child: ErrorText('${e.key} : ${e.value}')),
              const SizedBox(height: 8),
              for (final i in v.items)
                Card(
                  key: Key('backup-${i.target}'),
                  child: InkWell(
                    borderRadius: BorderRadius.circular(12),
                    onTap: () => showModalBottomSheet<void>(
                      context: context,
                      isScrollControlled: true,
                      showDragHandle: true,
                      builder: (_) => _BackupSheet(item: i),
                    ),
                    child: Padding(
                      padding: const EdgeInsets.all(12),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(
                            children: [
                              StatusDot(i.status),
                              const SizedBox(width: 10),
                              Expanded(
                                child: Text(trTarget(i.target), style: const TextStyle(fontWeight: FontWeight.w600)),
                              ),
                              Text(ageLabel(i.ageH), style: TextStyle(color: i.status.color)),
                            ],
                          ),
                          const SizedBox(height: 4),
                          Text(
                            [i.source, if (i.host.isNotEmpty) i.host].join(' · '),
                            style: Theme.of(context).textTheme.bodySmall,
                          ),
                          if (i.anomalies.isNotEmpty || i.points == 0) ...[
                            const SizedBox(height: 6),
                            Text(i.anomalies.isEmpty ? i.message : i.anomalies.join(' ; ')),
                          ],
                          const SizedBox(height: 8),
                          HistoryStrip(days: i.history),
                        ],
                      ),
                    ),
                  ),
                ),
            ],
          ),
        );
      },
    ),
  );
}

/// Âge du dernier point valide, en clair.
String ageLabel(double h) {
  if (h < 0) return tr('aucun point');
  if (h < 1) return tr('il y a {0} min', [(h * 60).round()]);
  if (h < 48) return tr('il y a {0} h', [h.floor()]);
  return tr('il y a {0} j', [(h / 24).floor()]);
}

String sizeLabel(int b) {
  var f = b.toDouble();
  final units = isEnglish ? ['B', 'kB', 'MB', 'GB', 'TB'] : ['o', tr('Ko'), 'Mo', tr('Go'), tr('To')];
  for (final u in units) {
    if (f < 1000 || u == units.last) return u == units.first ? '$b $u' : '${decimal(f, 1)} $u';
    f /= 1000;
  }
  return '';
}

String durationLabel(double s) {
  final m = (s / 60).round();
  final mm = (m % 60).toString().padLeft(2, '0');
  return m < 60 ? '$m min' : (isEnglish ? '${m ~/ 60}h$mm' : '${m ~/ 60} h $mm');
}

/// 90 jours en petites cases : vert, orange, rouge, gris (pas de relevé).
class HistoryStrip extends StatelessWidget {
  final List<BackupDay> days;
  final int span;
  const HistoryStrip({super.key, required this.days, this.span = 90});

  @override
  Widget build(BuildContext context) {
    final byDate = {for (final d in days) d.date: d};
    final today = DateTime.now();
    final empty = Theme.of(context).colorScheme.surfaceContainerHighest;
    return LayoutBuilder(
      builder: (context, c) {
        final n = span;
        final w = c.maxWidth / n;
        return SizedBox(
          height: 14,
          child: Row(
            children: [
              for (var i = n - 1; i >= 0; i--)
                Builder(
                  builder: (_) {
                    final d = today.subtract(Duration(days: i));
                    final key = '${d.year}-${d.month.toString().padLeft(2, '0')}-${d.day.toString().padLeft(2, '0')}';
                    final day = byDate[key];
                    return Container(
                      width: w,
                      padding: EdgeInsets.symmetric(horizontal: w > 3 ? 0.5 : 0),
                      child: Container(color: day == null ? empty : day.status.color),
                    );
                  },
                ),
            ],
          ),
        );
      },
    );
  }
}

class _BackupSheet extends StatelessWidget {
  final BackupItem item;
  const _BackupSheet({required this.item});

  @override
  Widget build(BuildContext context) {
    final i = item;
    final t = Theme.of(context).textTheme;
    String date(DateTime d) => tr('{0}/{1} à {2} h {3}', [
      d.day.toString().padLeft(2, '0'),
      d.month.toString().padLeft(2, '0'),
      d.hour.toString().padLeft(2, '0'),
      d.minute.toString().padLeft(2, '0'),
    ]);
    Widget row(String k, String v) => Padding(
      padding: const EdgeInsets.symmetric(vertical: 3),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(width: 150, child: Text(k, style: t.bodySmall)),
          Expanded(child: Text(v)),
        ],
      ),
    );
    final recent = i.history.reversed.take(30).toList();
    return DraggableScrollableSheet(
      expand: false,
      initialChildSize: 0.7,
      builder: (context, scroll) => ListView(
        controller: scroll,
        padding: const EdgeInsets.fromLTRB(20, 0, 20, 32),
        children: [
          Row(
            children: [
              StatusDot(i.status, size: 12),
              const SizedBox(width: 10),
              Expanded(child: Text(trTarget(i.target), style: t.titleLarge)),
            ],
          ),
          const SizedBox(height: 12),
          row(tr('Dernier point valide'), i.last == null ? tr('aucun') : '${date(i.last!)} (${ageLabel(i.ageH)})'),
          row(
            tr('Points gardés'),
            i.oldest == null ? '${i.points}' : tr('{0}, depuis le {1}', [i.points, date(i.oldest!)]),
          ),
          if (i.size > 0)
            row(
              tr('Taille'),
              '${sizeLabel(i.size)}${i.medianSize > 0 ? tr(' (habituellement {0})', [sizeLabel(i.medianSize)]) : ''}',
            ),
          if (i.duration > 0)
            row(
              tr('Durée'),
              '${durationLabel(i.duration)}${i.medianDuration > 0 ? tr(' (habituellement {0})', [durationLabel(i.medianDuration)]) : ''}',
            ),
          if (i.failures > 0) row(tr('Échecs depuis'), '${i.failures}'),
          row('Source', [i.source, if (i.host.isNotEmpty) i.host].join(' · ')),
          if (i.anomalies.isNotEmpty) ...[
            const SizedBox(height: 12),
            for (final a in i.anomalies)
              Padding(
                padding: const EdgeInsets.only(bottom: 4),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Icon(Icons.warning_amber_rounded, size: 18, color: i.status.color),
                    const SizedBox(width: 8),
                    Expanded(child: Text(a)),
                  ],
                ),
              ),
          ],
          SectionTitle(tr('90 derniers jours')),
          HistoryStrip(days: i.history),
          const SizedBox(height: 12),
          for (final d in recent)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 3),
              child: Row(
                children: [
                  StatusDot(d.status, size: 8),
                  const SizedBox(width: 8),
                  SizedBox(width: 90, child: Text(d.date.split('-').reversed.take(2).join('/'))),
                  Expanded(
                    child: Text(
                      tr('{0} point{1} · {2}{3}', [
                        d.points,
                        d.points > 1 ? 's' : '',
                        ageLabel(d.ageH),
                        d.size > 0 ? ' · ${sizeLabel(d.size)}' : '',
                      ]),
                      style: t.bodySmall,
                    ),
                  ),
                ],
              ),
            ),
        ],
      ),
    );
  }
}
