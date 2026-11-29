import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';

/// Agents rattachés au hub : validation des nouvelles demandes, retrait.
class AgentsView extends StatefulWidget {
  final Site site;
  const AgentsView({super.key, required this.site});

  @override
  State<AgentsView> createState() => _AgentsViewState();
}

class _AgentsViewState extends State<AgentsView> {
  List<Member>? _agents;
  Object? _error;

  VigixApi get _api => VigixApi(widget.site);

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final a = await _api.agents();
      if (!mounted) return;
      setState(() {
        _agents = a;
        _error = null;
      });
    } catch (e) {
      if (mounted) setState(() => _error = e);
    }
  }

  Future<void> _do(Future<void> Function() action, String done) async {
    try {
      await action();
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(done)));
      await _load();
    } catch (e) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('$e')));
    }
  }

  Future<void> _confirmRemove(Member m) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(m.accepted ? 'Retirer ${m.host} ?' : 'Refuser ${m.host} ?'),
        content: Text(
          m.accepted
              ? 'Le hub ne surveillera plus cette machine. Elle pourra redemander à rejoindre le hub.'
              : 'La demande sera supprimée.',
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Annuler')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: Text(m.accepted ? 'Retirer' : 'Refuser')),
        ],
      ),
    );
    if (ok == true) await _do(() => _api.remove(m.id), '${m.host} retiré');
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final agents = _agents;
    if (agents == null && _error == null) return const Center(child: CircularProgressIndicator());
    if (agents == null) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(32),
          child: Text('$_error', textAlign: TextAlign.center),
        ),
      );
    }
    final pending = agents.where((a) => !a.accepted).toList();
    final accepted = agents.where((a) => a.accepted).toList();

    return RefreshIndicator(
      onRefresh: _load,
      child: ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
        children: [
          if (pending.isNotEmpty) ...[
            Padding(
              padding: const EdgeInsets.fromLTRB(4, 16, 4, 10),
              child: Text('Demandes à valider', style: t.titleMedium),
            ),
            for (final m in pending)
              Padding(
                padding: const EdgeInsets.only(bottom: 10),
                child: Card(
                  child: Padding(
                    padding: const EdgeInsets.all(16),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            Icon(Icons.fiber_new_outlined, color: Theme.of(context).colorScheme.primary),
                            const SizedBox(width: 12),
                            Expanded(child: Text(m.host, style: t.titleMedium)),
                          ],
                        ),
                        const SizedBox(height: 6),
                        Text('${m.url}\nIdentifiant ${m.id}', style: t.bodySmall),
                        const SizedBox(height: 6),
                        const Text('Valide uniquement une machine que tu as installée toi-même.'),
                        const SizedBox(height: 12),
                        Row(
                          mainAxisAlignment: MainAxisAlignment.end,
                          children: [
                            TextButton(onPressed: () => _confirmRemove(m), child: const Text('Refuser')),
                            const SizedBox(width: 8),
                            FilledButton(
                              onPressed: () => _do(() => _api.accept(m.id), '${m.host} validé'),
                              child: const Text('Valider'),
                            ),
                          ],
                        ),
                      ],
                    ),
                  ),
                ),
              ),
          ],
          Padding(
            padding: const EdgeInsets.fromLTRB(4, 16, 4, 10),
            child: Text('Agents du site', style: t.titleMedium),
          ),
          if (accepted.isEmpty)
            const Card(
              child: ListTile(
                leading: Icon(Icons.info_outline),
                title: Text('Aucun autre agent pour l\'instant'),
                subtitle: Text('Installe Vigix sur une autre machine du réseau : elle se présentera ici.'),
              ),
            )
          else
            Card(
              child: Column(
                children: [
                  for (final m in accepted)
                    ListTile(
                      leading: Icon(
                        m.lastError.isEmpty ? Icons.check_circle : Icons.error,
                        color: m.lastError.isEmpty ? Status.ok.color : Status.critical.color,
                      ),
                      title: Text(m.host),
                      subtitle: Text(m.lastError.isNotEmpty ? m.lastError : m.url),
                      trailing: IconButton(
                        tooltip: 'Retirer',
                        icon: const Icon(Icons.more_vert),
                        onPressed: () => _confirmRemove(m),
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
