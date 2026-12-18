import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';
import '../theme/palette.dart';
import '../i18n.dart';

/// Agents rattachés au hub : validation des nouvelles demandes, retrait.
class AgentsView extends StatefulWidget {
  final Site site;
  const AgentsView({super.key, required this.site});

  @override
  State<AgentsView> createState() => _AgentsViewState();
}

class _AgentsViewState extends State<AgentsView> {
  List<Member>? _agents;
  StackInfo? _stack;
  AgentUpdates? _updates;
  Timer? _follow; // suivi d'une mise à jour en cours
  Object? _error;

  VigixApi get _api => VigixApi(widget.site);

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final st = await _api.stack();
      final up = await _api.updates(refresh: true); // écran ouvert : version publiée à jour
      List<Member> a;
      try {
        a = await _api.agents();
      } on VigixException catch (e) {
        if (e.unreachable) rethrow;
        a = []; // agent de secours en relève : pas de liste d'adhésions
      }
      if (!mounted) return;
      setState(() {
        _agents = a;
        _stack = st;
        _updates = up;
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
        title: Text(m.accepted ? tr('Retirer {0} ?', [m.host]) : tr('Refuser {0} ?', [m.host])),
        content: Text(
          m.accepted
              ? tr('Le hub ne surveillera plus cette machine. Elle pourra redemander à rejoindre le hub.')
              : tr('La demande sera supprimée.'),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: Text(tr('Annuler'))),
          FilledButton(
            onPressed: () => Navigator.pop(ctx, true),
            child: Text(m.accepted ? tr('Retirer') : tr('Refuser')),
          ),
        ],
      ),
    );
    if (ok == true) await _do(() => _api.remove(m.id), tr('{0} retiré', [m.host]));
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
          if (_updates != null) ..._updateSection(context, _updates!),
          if (_stack != null) ..._stackSection(context, _stack!),
          if (pending.isNotEmpty) ...[
            Padding(
              padding: const EdgeInsets.fromLTRB(4, 16, 4, 10),
              child: Text(tr('Demandes à valider'), style: t.titleMedium),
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
                        Text(tr('Valide uniquement une machine que tu as installée toi-même.')),
                        const SizedBox(height: 12),
                        Row(
                          mainAxisAlignment: MainAxisAlignment.end,
                          children: [
                            TextButton(onPressed: () => _confirmRemove(m), child: Text(tr('Refuser'))),
                            const SizedBox(width: 8),
                            FilledButton(
                              onPressed: () => _do(() => _api.accept(m.id), tr('{0} validé', [m.host])),
                              child: Text(tr('Valider')),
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
            child: Text(tr('Agents du site'), style: t.titleMedium),
          ),
          if (accepted.isEmpty && (_stack?.members.length ?? 0) > 1)
            const SizedBox.shrink()
          else if (accepted.isEmpty)
            Card(
              child: ListTile(
                leading: Icon(Icons.info_outline),
                title: Text(tr('Aucun autre agent pour l\'instant')),
                subtitle: Text(tr('Installe Vigix sur une autre machine du réseau : elle se présentera ici.')),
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
                        tooltip: tr('Retirer'),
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

  List<Widget> _stackSection(BuildContext context, StackInfo st) {
    final t = Theme.of(context).textTheme;
    final members = [...st.members]
      ..sort((a, b) => a.isMaster != b.isMaster ? (a.isMaster ? -1 : 1) : b.priority.compareTo(a.priority));
    final canSwitch = members.length > 1 && members.where((m) => !m.offline).length > 1;
    return [
      Padding(
        padding: const EdgeInsets.fromLTRB(4, 12, 4, 6),
        child: Text(tr('Pile'), style: t.titleMedium),
      ),
      Padding(
        padding: const EdgeInsets.fromLTRB(4, 0, 4, 10),
        child: Text(
          members.length > 1
              ? tr(
                  'Comme un stack de switchs : le maître surveille tout et copie son état sur les agents de secours. S\'il ne répond plus pendant 30 s, le mieux classé prend le relais.',
                )
              : tr(
                  'Un seul agent : installe Vigix sur une deuxième machine pour qu\'elle prenne le relais si celle-ci tombe.',
                ),
          style: t.bodySmall?.copyWith(color: Vx.muted),
        ),
      ),
      if (st.relay)
        Card(
          color: const Color(0xFF231B0B),
          child: ListTile(
            leading: const Icon(Icons.swap_horiz, color: Vx.warning),
            title: Text(tr('Relève en cours')),
            subtitle: Text(
              tr('{0} remplace le maître. Les réglages se modifient à son retour.', [
                members.firstWhere((m) => m.self, orElse: () => members.first).host,
              ]),
            ),
          ),
        ),
      Card(
        child: Column(
          children: [
            for (final m in members)
              ListTile(
                leading: _roleIcon(m),
                title: Text(m.host + (m.self ? tr('  · répond à l\'appli') : '')),
                subtitle: Text(tr('{0} · priorité {1}', [_roleLabel(m), m.priority])),
                trailing: st.editable
                    ? IconButton(
                        tooltip: tr('Changer la priorité'),
                        icon: const Icon(Icons.tune),
                        onPressed: () => _editPriority(m),
                      )
                    : null,
              ),
          ],
        ),
      ),
      if (canSwitch && !st.relay)
        Padding(
          padding: const EdgeInsets.only(top: 10),
          child: OutlinedButton.icon(
            icon: const Icon(Icons.swap_horiz),
            label: Text(tr('Basculer maintenant')),
            onPressed: _confirmSwitchover,
          ),
        ),
    ];
  }

  static Widget _roleIcon(StackMember m) => switch (m.role) {
    'master' => const Icon(Icons.star_rounded, color: Vx.accent),
    'offline' => const Icon(Icons.cloud_off, color: Vx.critical),
    _ => const Icon(Icons.shield_outlined, color: Vx.muted),
  };

  static String _roleLabel(StackMember m) => switch (m.role) {
    'master' => tr('Maître'),
    'offline' => tr('Hors ligne'),
    _ => tr('Secours'),
  };

  Future<void> _confirmSwitchover() async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(tr('Basculer sur un agent de secours ?')),
        content: Text(
          tr(
            'Le maître cède sa place pendant 10 minutes : le mieux classé des agents de secours prend la main (alertes, appli, accès distant). Pratique pour vérifier que la relève fonctionne.',
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: Text(tr('Annuler'))),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: Text(tr('Basculer'))),
        ],
      ),
    );
    if (ok == true) await _do(_api.switchover, tr('Bascule demandée : le secours prend la main d\'ici 30 s'));
  }

  Future<void> _editPriority(StackMember m) async {
    var value = m.priority.toDouble();
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, set) => AlertDialog(
          title: Text(tr('Priorité de {0}', [m.host])),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text('${value.round()}', style: Theme.of(ctx).textTheme.headlineMedium),
              Slider(value: value, min: 1, max: 255, divisions: 254, onChanged: (v) => set(() => value = v)),
              Text(tr('La plus haute priorité est maître ; à égalité, le plus ancien dans la pile.')),
            ],
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx, false), child: Text(tr('Annuler'))),
            FilledButton(onPressed: () => Navigator.pop(ctx, true), child: Text(tr('Enregistrer'))),
          ],
        ),
      ),
    );
    if (ok == true) await _do(() => _api.setPriority(m.id, value.round()), tr('Priorité enregistrée'));
  }

  @override
  void dispose() {
    _follow?.cancel();
    super.dispose();
  }

  List<Widget> _updateSection(BuildContext context, AgentUpdates u) {
    final t = Theme.of(context).textTheme;
    final latest = u.latest;
    Widget stepIcon(String state) => switch (state) {
      'done' => const Icon(Icons.check_circle, color: Vx.ok, size: 20),
      'failed' => const Icon(Icons.error, color: Vx.critical, size: 20),
      'skipped' => const Icon(Icons.remove_circle_outline, color: Vx.dim, size: 20),
      'updating' => const SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2)),
      _ => const Icon(Icons.schedule, color: Vx.muted, size: 20),
    };
    return [
      Padding(
        padding: const EdgeInsets.fromLTRB(4, 12, 4, 6),
        child: Text(tr('Mises à jour'), style: t.titleMedium),
      ),
      Card(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 12, 16, 12),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                latest == null
                    ? tr('Impossible de vérifier les versions : {0}', [u.checkError ?? tr('pas de réponse')])
                    : (u.available
                          ? tr('Version {0} disponible', [latest])
                          : tr('Tous les agents sont à jour ({0})', [latest])),
                style: t.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
              ),
              const SizedBox(height: 8),
              if (u.running || u.steps.isNotEmpty)
                for (final st in u.steps)
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 4),
                    child: Row(
                      children: [
                        stepIcon(st.state),
                        const SizedBox(width: 10),
                        Expanded(child: Text(st.host)),
                        Text(
                          st.error ?? (st.state == 'done' ? (u.target ?? '') : st.from),
                          style: t.bodySmall?.copyWith(color: st.error != null ? Vx.critical : Vx.muted),
                        ),
                      ],
                    ),
                  )
              else
                for (final a in u.agents)
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 3),
                    child: Row(
                      children: [
                        Icon(
                          !a.online
                              ? Icons.cloud_off
                              : (latest != null && a.version != latest ? Icons.arrow_circle_up : Icons.check_circle),
                          size: 18,
                          color: !a.online ? Vx.dim : (latest != null && a.version != latest ? Vx.warning : Vx.ok),
                        ),
                        const SizedBox(width: 10),
                        Expanded(child: Text(a.host)),
                        Text(a.online ? a.version : tr('hors ligne'), style: t.bodySmall?.copyWith(color: Vx.muted)),
                      ],
                    ),
                  ),
              if (u.error != null)
                Padding(
                  padding: const EdgeInsets.only(top: 6),
                  child: Text(u.error!, style: t.bodySmall?.copyWith(color: Vx.critical)),
                ),
              if (u.running)
                Padding(
                  padding: const EdgeInsets.only(top: 6),
                  child: Text(
                    tr('Les secours se mettent à jour un par un, le maître en dernier : la surveillance continue.'),
                    style: t.bodySmall?.copyWith(color: Vx.muted),
                  ),
                )
              else if (u.available && u.canUpdate)
                Padding(
                  padding: const EdgeInsets.only(top: 8),
                  child: FilledButton.icon(
                    icon: const Icon(Icons.system_update_alt),
                    label: Text(tr('Mettre à jour la pile en {0}', [latest])),
                    onPressed: _confirmUpdate,
                  ),
                )
              else if (u.available)
                Padding(
                  padding: const EdgeInsets.only(top: 6),
                  child: Text(
                    tr('La mise à jour se lance quand le hub est maître.'),
                    style: t.bodySmall?.copyWith(color: Vx.muted),
                  ),
                ),
            ],
          ),
        ),
      ),
    ];
  }

  Future<void> _confirmUpdate() async {
    final u = _updates!;
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(tr('Mettre à jour en {0} ?', [u.latest])),
        content: Text(
          tr(
            'Chaque agent télécharge la nouvelle version, vérifie sa signature, puis redémarre. Les agents de secours passent d\'abord, un par un ; le maître en dernier, pendant qu\'un secours à jour prend le relais.',
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: Text(tr('Annuler'))),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: Text(tr('Mettre à jour'))),
        ],
      ),
    );
    if (ok != true) return;
    await _do(_api.startUpdate, tr('Mise à jour lancée'));
    _follow?.cancel();
    _follow = Timer.periodic(const Duration(seconds: 4), (timer) async {
      try {
        final up = await _api.updates();
        if (!mounted) return;
        setState(() => _updates = up);
        if (up == null || !up.running) timer.cancel();
      } catch (_) {
        // le maître redémarre : on réessaie au prochain passage
      }
    });
  }
}
