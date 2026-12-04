import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';
import '../widgets/common.dart';

/// Rapports mensuels (offre Entreprise) : le même contenu que le PDF envoyé le 1er.
class ReportsScreen extends StatefulWidget {
  final VigixApi api;
  const ReportsScreen({super.key, required this.api});

  @override
  State<ReportsScreen> createState() => _ReportsScreenState();
}

class _ReportsScreenState extends State<ReportsScreen> {
  late Future<ReportsList> _list = widget.api.reports();
  Future<ReportSummary>? _report;
  String? _month;
  bool _sending = false;

  void _open(String month) => setState(() {
    _month = month;
    _report = widget.api.report(month);
  });

  Future<void> _send(ReportMonth m) async {
    setState(() => _sending = true);
    final messenger = ScaffoldMessenger.of(context);
    try {
      await widget.api.sendReport(m.month);
      messenger.showSnackBar(SnackBar(content: Text('Rapport de ${m.title.toLowerCase()} envoyé par e-mail.')));
      setState(() => _list = widget.api.reports());
    } catch (e) {
      messenger.showSnackBar(SnackBar(content: Text('Envoi impossible : ${e is VigixException ? e.message : e}')));
    } finally {
      if (mounted) setState(() => _sending = false);
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: const Text('Rapports mensuels')),
    body: FutureBuilder<ReportsList>(
      future: _list,
      builder: (context, snap) {
        if (snap.hasError) {
          return ErrorView(error: snap.error, onRetry: () => setState(() => _list = widget.api.reports()));
        }
        if (!snap.hasData) return const Center(child: CircularProgressIndicator());
        final l = snap.data!;
        if (l.months.isEmpty) {
          return const Center(
            child: Padding(
              padding: EdgeInsets.all(32),
              child: Text('Le premier rapport se remplit dès maintenant.', textAlign: TextAlign.center),
            ),
          );
        }
        if (_month == null) WidgetsBinding.instance.addPostFrameCallback((_) => _open(l.months.first.month));
        final cur = l.months.firstWhere((m) => m.month == _month, orElse: () => l.months.first);
        return ListView(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
          children: [
            SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: Row(
                children: [
                  for (final m in l.months)
                    Padding(
                      padding: const EdgeInsets.only(right: 8),
                      child: ChoiceChip(
                        label: Text(m.current ? '${m.title} (en cours)' : m.title),
                        selected: m.month == cur.month,
                        onSelected: (_) => _open(m.month),
                      ),
                    ),
                ],
              ),
            ),
            const SizedBox(height: 8),
            Row(
              children: [
                Expanded(
                  child: Text(
                    !l.email
                        ? 'Envoi par e-mail : configure la section « email » de l\'agent.'
                        : cur.sent != null
                        ? 'Envoyé par e-mail le ${_date(cur.sent!)}.'
                        : cur.current
                        ? 'Envoyé automatiquement le 1er du mois prochain.'
                        : 'Pas encore envoyé.',
                    style: Theme.of(context).textTheme.bodySmall,
                  ),
                ),
                if (l.email)
                  TextButton.icon(
                    key: const Key('report-send'),
                    onPressed: _sending ? null : () => _send(cur),
                    icon: const Icon(Icons.send_outlined, size: 18),
                    label: const Text('Envoyer'),
                  ),
              ],
            ),
            if (_report != null)
              FutureBuilder<ReportSummary>(
                key: ValueKey(_month),
                future: _report,
                builder: (context, s) {
                  if (s.hasError) return ErrorText(s.error!);
                  if (!s.hasData) {
                    return const Padding(
                      padding: EdgeInsets.all(32),
                      child: Center(child: CircularProgressIndicator()),
                    );
                  }
                  return _ReportView(r: s.data!);
                },
              ),
          ],
        );
      },
    ),
  );
}

String _date(DateTime d) =>
    '${d.day.toString().padLeft(2, '0')}/${d.month.toString().padLeft(2, '0')} à ${d.hour.toString().padLeft(2, '0')} h ${d.minute.toString().padLeft(2, '0')}';

String _pct(double v) => '${v.toStringAsFixed(2).replaceAll('.', ',')} %';

class _ReportView extends StatelessWidget {
  final ReportSummary r;
  const _ReportView({required this.r});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final muted = TextStyle(color: Theme.of(context).colorScheme.onSurfaceVariant);
    Widget kpi(String v, String l) => Expanded(
      child: Column(
        children: [
          Text(v, style: t.titleLarge?.copyWith(fontWeight: FontWeight.w700)),
          Text(l, style: t.bodySmall, textAlign: TextAlign.center),
        ],
      ),
    );
    Widget none(String s) => Padding(
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Text(s, style: muted),
    );
    Status availStatus(double p) => p < 99 ? Status.critical : (p < 99.9 ? Status.warning : Status.ok);

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Card(
          child: Padding(
            padding: const EdgeInsets.symmetric(vertical: 14, horizontal: 8),
            child: Row(
              children: [
                kpi(_pct(r.availability), 'disponibilité'),
                kpi('${r.incidents.length}', 'incidents'),
                kpi(r.downTotal, 'd\'arrêt'),
                if (r.backups.isNotEmpty) kpi('${r.backupsOk}/${r.backups.length}', 'sauvegardes à jour'),
              ],
            ),
          ),
        ),
        const SectionTitle('Disponibilité'),
        if (r.devices.isEmpty) none('Aucun appareil suivi.'),
        for (final d in r.devices.take(30))
          ListTile(
            dense: true,
            contentPadding: EdgeInsets.zero,
            leading: StatusDot(availStatus(d.percent)),
            title: Text(d.target),
            subtitle: d.down == '0 min' ? null : Text('arrêt : ${d.down}'),
            trailing: Text(_pct(d.percent), style: const TextStyle(fontWeight: FontWeight.w600)),
          ),
        const SectionTitle('Incidents'),
        if (r.incidents.isEmpty) none('Aucun incident.'),
        for (final i in r.incidents)
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: const StatusDot(Status.critical),
            title: Text(
              '${i.start == null ? '' : '${_date(i.start!)} · '}${i.target} · ${i.duration}${i.ongoing ? ' (en cours)' : ''}',
            ),
            subtitle: i.text.isEmpty ? null : Text(i.text),
          ),
        const SectionTitle('Sauvegardes'),
        if (r.backups.isEmpty) none('Aucune sauvegarde suivie.'),
        for (final b in r.backups)
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: StatusDot(b.status),
            title: Text(b.target),
            subtitle: Text(
              '${b.okDays} j OK${b.badDays > 0 ? ', ${b.badDays} j en défaut' : ''}${b.info.isEmpty ? '' : '\n${b.info}'}',
            ),
          ),
        const SectionTitle('Nouveaux appareils'),
        if (r.newDevices.isEmpty) none('Aucun nouvel appareil.'),
        for (final d in r.newDevices)
          ListTile(
            dense: true,
            contentPadding: EdgeInsets.zero,
            leading: const Icon(Icons.fiber_new_outlined),
            title: Text(d.info),
            subtitle: d.first == null ? null : Text(_date(d.first!)),
          ),
        const SectionTitle('Mises à jour en retard'),
        if (r.updates.isEmpty) none('Tous les hôtes sont à jour.'),
        for (final u in r.updates)
          ListTile(
            dense: true,
            contentPadding: EdgeInsets.zero,
            leading: const StatusDot(Status.warning),
            title: Text(u.host),
            subtitle: Text(u.message),
          ),
      ],
    );
  }
}
