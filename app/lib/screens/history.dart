import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';
import '../widgets/common.dart';
import '../i18n.dart';

String _two(int n) => n.toString().padLeft(2, '0');
String clockLabel(DateTime d) =>
    isEnglish ? '${_two(d.hour)}:${_two(d.minute)}' : '${_two(d.hour)} h ${_two(d.minute)}';

String durationLabel(Duration d) {
  if (d.inMinutes < 1) return tr('moins d\'une minute');
  if (d.inHours < 1) return '${d.inMinutes} min';
  if (d.inDays < 1) {
    return isEnglish ? '${d.inHours}h${_two(d.inMinutes % 60)}' : '${d.inHours} h ${_two(d.inMinutes % 60)}';
  }
  return isEnglish ? '${d.inDays}d ${d.inHours % 24}h' : '${d.inDays} j ${d.inHours % 24} h';
}

String dayLabel(DateTime d) {
  final now = DateTime.now();
  final day = DateTime(d.year, d.month, d.day);
  final today = DateTime(now.year, now.month, now.day);
  final diff = today.difference(day).inDays;
  if (diff == 0) return tr('Aujourd\'hui');
  if (diff == 1) return tr('Hier');
  final y = d.year == now.year ? '' : ' ${d.year}';
  return isEnglish ? '${shortMonth(d.month)} ${d.day}$y' : '${d.day} ${shortMonth(d.month)}$y';
}

/// « Coupure de 14 h 02 à 14 h 35 · 33 min », « En cours depuis 14 h 02 · 12 min ».
String spanLabel(HistoryEvent e) {
  final what = e.status == Status.critical
      ? (const {'cible', 'agent'}.contains(e.check) ? tr('Coupure') : tr('Panne'))
      : tr('Alerte');
  if (e.ongoing) return tr('En cours depuis {0} · {1}', [clockLabel(e.start), durationLabel(e.duration)]);
  final end = e.end!;
  final sameDay = end.year == e.start.year && end.month == e.start.month && end.day == e.start.day;
  return tr('{0} de {1} à {2}{3} · {4}', [
    what,
    clockLabel(e.start),
    sameDay ? '' : '${dayLabel(end).toLowerCase()} ',
    clockLabel(end),
    durationLabel(e.duration),
  ]);
}

/// Une ligne d'historique.
class HistoryTile extends StatelessWidget {
  final HistoryEvent event;
  final bool showName;
  const HistoryTile({super.key, required this.event, this.showName = true});

  @override
  Widget build(BuildContext context) {
    final e = event;
    final t = Theme.of(context).textTheme;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Padding(padding: const EdgeInsets.only(top: 4), child: StatusDot(e.ongoing ? e.status : e.status, size: 10)),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (showName) Text(e.name, style: const TextStyle(fontWeight: FontWeight.w600)),
                Text(
                  spanLabel(e),
                  style: TextStyle(
                    color: e.ongoing ? e.status.color : null,
                    fontWeight: e.ongoing ? FontWeight.w600 : null,
                  ),
                ),
                if (e.message.isNotEmpty)
                  Text(e.message, maxLines: 3, overflow: TextOverflow.ellipsis, style: t.bodySmall),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

/// Historique des incidents du site : coupures et alertes, avec leurs heures.
class HistoryScreen extends StatefulWidget {
  final VigixApi api;
  final String? target; // un seul élément
  final String? title;
  const HistoryScreen({super.key, required this.api, this.target, this.title});

  @override
  State<HistoryScreen> createState() => _HistoryScreenState();
}

class _HistoryScreenState extends State<HistoryScreen> {
  int _days = 7;
  late Future<List<HistoryEvent>> _future = _load();

  Future<List<HistoryEvent>> _load() => widget.api.events(days: _days, target: widget.target);

  void _set(int d) => setState(() {
    _days = d;
    _future = _load();
  });

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: Text(widget.title ?? tr('Historique'))),
    body: Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 4, 16, 4),
          child: SegmentedButton<int>(
            segments: const [
              ButtonSegment(value: 1, label: Text('24 h')),
              ButtonSegment(value: 7, label: Text('7 j')),
              ButtonSegment(value: 30, label: Text('30 j')),
              ButtonSegment(value: 90, label: Text('90 j')),
            ],
            selected: {_days},
            onSelectionChanged: (v) => _set(v.first),
          ),
        ),
        Expanded(
          child: FutureBuilder<List<HistoryEvent>>(
            future: _future,
            builder: (context, snap) {
              if (snap.hasError) return ErrorView(error: snap.error, onRetry: () => _set(_days));
              if (!snap.hasData) return const Center(child: CircularProgressIndicator());
              final list = snap.data!;
              if (list.isEmpty) {
                return Center(
                  child: Padding(
                    padding: const EdgeInsets.all(32),
                    child: Text(
                      _days == 1
                          ? tr('Aucun incident ces dernières 24 heures.')
                          : tr('Aucun incident sur les {0} derniers jours.', [_days]),
                      textAlign: TextAlign.center,
                    ),
                  ),
                );
              }
              final children = <Widget>[];
              String? day;
              for (final e in list) {
                final d = dayLabel(e.start);
                if (d != day) {
                  children.add(SectionTitle(d));
                  day = d;
                }
                children.add(HistoryTile(event: e, showName: widget.target == null));
              }
              final cuts = list.where((e) => const {'cible', 'agent'}.contains(e.check) && e.status == Status.critical);
              final total = cuts.fold(Duration.zero, (a, e) => a + e.duration);
              return RefreshIndicator(
                onRefresh: () async => _set(_days),
                child: ListView(
                  padding: const EdgeInsets.fromLTRB(16, 0, 16, 32),
                  children: [
                    Padding(
                      padding: const EdgeInsets.only(top: 8),
                      child: Text(
                        '${list.length} incident${list.length > 1 ? 's' : ''}'
                        '${cuts.isEmpty ? '' : tr(' · {0} coupure{1} ({2} au total)', [cuts.length, cuts.length > 1 ? 's' : '', durationLabel(total)])}',
                        style: Theme.of(context).textTheme.bodySmall,
                      ),
                    ),
                    ...children,
                  ],
                ),
              );
            },
          ),
        ),
      ],
    ),
  );
}

/// Aperçu sur l'accueil : les derniers incidents, et l'accès à tout l'historique.
class HistoryPreview extends StatefulWidget {
  final VigixApi api;
  final DateTime? stamp; // relu à chaque actualisation
  const HistoryPreview({super.key, required this.api, this.stamp});

  @override
  State<HistoryPreview> createState() => _HistoryPreviewState();
}

class _HistoryPreviewState extends State<HistoryPreview> {
  List<HistoryEvent>? _list;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void didUpdateWidget(HistoryPreview old) {
    super.didUpdateWidget(old);
    if (old.stamp != widget.stamp) _load();
  }

  Future<void> _load() async {
    try {
      final l = await widget.api.events(days: 7);
      if (mounted) setState(() => _list = l);
    } catch (_) {
      // agent plus ancien : pas d'historique
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = _list;
    if (l == null) return const SizedBox.shrink();
    void open() => Navigator.of(context).push(MaterialPageRoute(builder: (_) => HistoryScreen(api: widget.api)));
    return Column(
      key: const Key('history-preview'),
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Expanded(child: SectionTitle(tr('Historique'))),
            TextButton(key: const Key('history-all'), onPressed: open, child: Text(tr('Tout voir'))),
          ],
        ),
        if (l.isEmpty)
          Text(tr('Aucun incident ces 7 derniers jours.'), style: Theme.of(context).textTheme.bodySmall)
        else
          for (final e in l.take(3))
            InkWell(
              onTap: open,
              child: HistoryTile(event: e),
            ),
      ],
    );
  }
}
