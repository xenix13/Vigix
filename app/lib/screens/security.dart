import 'package:flutter/foundation.dart';
import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';
import '../theme/palette.dart';
import '../widgets/common.dart';
import '../i18n.dart';

/// Écran Sécurité (Protect) : état du réseau, points à traiter, contrôles et appareils.
class SecurityScreen extends StatefulWidget {
  final Site site;
  // Onglet de l'accueil (sans barre de titre) : rechargé à chaque affichage.
  final ValueListenable<bool>? visible;
  final VoidCallback? onChanged; // appareil reconnu : l'accueil met sa pastille à jour
  const SecurityScreen({super.key, required this.site, this.visible, this.onChanged});

  @override
  State<SecurityScreen> createState() => _SecurityScreenState();
}

enum _Filter { recent, all }

class _SecurityScreenState extends State<SecurityScreen> {
  late final VigixApi _api = VigixApi(widget.site);
  ProtectView? _view;
  List<Result> _results = [];
  bool _loading = true;
  String? _error;
  _Filter _filter = _Filter.recent;
  final Set<String> _busy = {};

  @override
  void initState() {
    super.initState();
    widget.visible?.addListener(_shown);
    _load();
  }

  @override
  void dispose() {
    widget.visible?.removeListener(_shown);
    super.dispose();
  }

  void _shown() {
    if (widget.visible!.value) _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = _view == null;
      _error = null;
    });
    try {
      final view = await _api.protect();
      final results = await _api
          .status()
          .then((s) => s.results.where((r) => r.check == 'protect').toList())
          .catchError((_) => <Result>[]);
      if (!mounted) return;
      setState(() {
        _view = view;
        _results = results;
        _loading = false;
      });
    } catch (e) {
      if (mounted) {
        setState(() {
          _error = '$e';
          _loading = false;
        });
      }
    }
  }

  Future<void> _approve(String mac) async {
    setState(() => _busy.add(mac));
    try {
      await _api.approveDevice(mac);
      await _load();
      widget.onChanged?.call();
    } catch (e) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('$e')));
    } finally {
      if (mounted) setState(() => _busy.remove(mac));
    }
  }

  Result? get _summary => _results.where((r) => r.labels['kind'] == 'summary').firstOrNull;
  List<Result> get _issues => securityIssues(_results);

  /// Nouveaux appareils signalés pour information (pas en alerte).
  List<Result> get _arrivals =>
      _results.where((r) => r.labels['kind'] == 'new_device' && r.status == Status.ok).toList();

  Widget _arrivalTile(Result r) {
    final mac = r.labels['mac'] ?? '';
    final vendor = r.labels['vendor'] ?? '';
    return ListTile(
      leading: const Icon(Icons.info_outline, color: Vx.accentSoft),
      title: Text(vendor.isNotEmpty ? '$vendor · ${r.labels['ip'] ?? ''}' : (r.labels['ip'] ?? mac)),
      subtitle: Text(r.message, maxLines: 2, overflow: TextOverflow.ellipsis),
      trailing: mac.isEmpty
          ? null
          : IconButton(
              tooltip: tr('C\'est à moi'),
              onPressed: _busy.contains(mac) ? null : () => _approve(mac),
              icon: const Icon(Icons.check_circle_outline),
            ),
    );
  }

  Set<String> get _newMacs => {
    for (final r in _results)
      if (r.labels['kind'] == 'new_device') r.labels['mac'] ?? '',
  };

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: widget.visible != null
          ? null
          : AppBar(
              title: Text(tr('Sécurité')),
              actions: [IconButton(tooltip: tr('Actualiser'), icon: const Icon(Icons.refresh), onPressed: _load)],
            ),
      body: _body(context),
    );
  }

  Widget _body(BuildContext context) {
    if (_loading) return const Center(child: CircularProgressIndicator());
    if (_error != null) return ErrorView(error: _error, onRetry: _load);
    final view = _view!;
    final locked = _summary?.labels['locked'] == 'true';
    if (!view.enabled) {
      return _Notice(
        icon: Icons.shield_outlined,
        title: tr('Surveillance inactive'),
        text: tr(
          'La sécurité du réseau tourne sur le hub du site. Active le hub sur un agent (hub.enabled dans sa configuration) pour surveiller le réseau.',
        ),
      );
    }
    if (locked) {
      return _Notice(
        icon: Icons.lock_outline,
        title: tr('Offre Protect'),
        text: tr(
          'Nouvel appareil, usurpation de la passerelle, DHCP pirate, DNS détourné : cette surveillance est incluse dans les offres Pro et Entreprise.',
        ),
      );
    }
    return RefreshIndicator(
      onRefresh: _load,
      child: ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: [
          _Header(issues: _issues, summary: _summary, learningUntil: view.learningUntil, newDevices: _arrivals.length),
          if (_issues.isNotEmpty) ...[SectionTitle(tr('À traiter')), for (final r in _issues) _issueCard(r)],
          if (_arrivals.isNotEmpty) ...[
            SectionTitle(tr('Nouveaux appareils'), trailing: '${_arrivals.length}'),
            Padding(
              padding: EdgeInsets.only(bottom: 8),
              child: Text(
                tr(
                  'Pour information : arrivés sur le réseau ces dernières 24 h. Rien à faire, sauf si l\'un d\'eux te paraît suspect.',
                ),
                style: TextStyle(color: Vx.muted, height: 1.35),
              ),
            ),
            Card(
              child: Column(
                children: [
                  for (final (i, r) in _arrivals.indexed) ...[
                    if (i > 0) const Divider(height: 1, indent: 56),
                    _arrivalTile(r),
                  ],
                ],
              ),
            ),
          ],
          SectionTitle(tr('Contrôles')),
          Card(child: Column(children: [for (final c in _controls()) c])),
          SectionTitle(tr('Appareils')),
          _deviceFilter(view),
          const SizedBox(height: 8),
          ..._deviceList(view),
        ],
      ),
    );
  }

  Widget _issueCard(Result r) {
    final mac = r.labels['mac'] ?? '';
    final isNew = r.labels['kind'] == 'new_device';
    return Card(
      margin: const EdgeInsets.only(bottom: 8),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 12, 12, 8),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(_kindIcon(r.labels['kind']), color: r.status.color, size: 20),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    isNew ? tr('Nouvel appareil') : r.shortTarget,
                    style: Theme.of(context).textTheme.titleSmall,
                  ),
                ),
                if (isNew)
                  Text(
                    mac,
                    style: const TextStyle(fontFamily: 'monospace', fontSize: 12, color: Vx.muted),
                  ),
              ],
            ),
            const SizedBox(height: 6),
            Text(r.message, style: const TextStyle(color: Vx.muted, height: 1.35)),
            if (isNew && mac.isNotEmpty)
              Align(
                alignment: Alignment.centerRight,
                child: TextButton.icon(
                  onPressed: _busy.contains(mac) ? null : () => _approve(mac),
                  icon: const Icon(Icons.check, size: 18),
                  label: Text(tr('C\'est à moi')),
                ),
              ),
          ],
        ),
      ),
    );
  }

  /// Les quatre contrôles permanents, avec l'état du moment.
  List<Widget> _controls() {
    Result? kind(String k) => _results.where((r) => r.labels['kind'] == k).firstOrNull;
    final spoof = kind('arp_spoof') ?? kind('gateway_change');
    final conflict = kind('ip_conflict');
    final rows = [
      (
        Icons.router_outlined,
        tr('Passerelle'),
        spoof?.status ?? Status.ok,
        spoof == null ? tr('Toujours le même appareil') : spoof.shortTarget,
      ),
      (
        Icons.compare_arrows,
        tr('Adresses IP'),
        conflict?.status ?? Status.ok,
        conflict == null ? tr('Aucun conflit') : conflict.shortTarget,
      ),
      _row(kind('dhcp'), Icons.dns_outlined, tr('Serveur DHCP')),
      _row(kind('dns'), Icons.travel_explore, tr('Résolution DNS')),
    ];
    return [
      for (final (i, (icon, title, status, text)) in rows.indexed) ...[
        if (i > 0) const Divider(height: 1, indent: 56),
        ListTile(
          leading: Icon(icon, color: Vx.muted),
          title: Text(title),
          subtitle: Text(text, maxLines: 2, overflow: TextOverflow.ellipsis),
          trailing: Icon(status.icon, color: status.color, size: 20),
        ),
      ],
    ];
  }

  (IconData, String, Status, String) _row(Result? r, IconData icon, String title) =>
      (icon, title, r?.status ?? Status.unknown, r?.message ?? tr('Premier contrôle dans quelques minutes'));

  Widget _deviceFilter(ProtectView view) {
    final recent = _recent(view).length;
    return SegmentedButton<_Filter>(
      segments: [
        ButtonSegment(value: _Filter.recent, label: Text(tr('Récents ({0})', [recent]))),
        ButtonSegment(value: _Filter.all, label: Text(tr('Tous ({0})', [view.devices.length]))),
      ],
      selected: {_filter},
      showSelectedIcon: false,
      onSelectionChanged: (s) => setState(() => _filter = s.first),
    );
  }

  /// Arrivés depuis moins de 7 jours, ou pas encore reconnus.
  List<ProtectDevice> _recent(ProtectView view) {
    final since = DateTime.now().subtract(const Duration(days: 7));
    final fresh = _newMacs;
    return view.devices.where((d) => d.first.isAfter(since) || fresh.contains(d.mac)).toList();
  }

  List<Widget> _deviceList(ProtectView view) {
    final list = _filter == _Filter.recent ? _recent(view) : view.devices;
    if (list.isEmpty) {
      return [
        Padding(
          padding: EdgeInsets.symmetric(vertical: 24),
          child: Center(
            child: Text(tr('Aucun appareil arrivé cette semaine.'), style: TextStyle(color: Vx.muted)),
          ),
        ),
      ];
    }
    final fresh = _newMacs;
    return [
      Card(
        child: Column(
          children: [
            for (final (i, d) in list.indexed) ...[
              if (i > 0) const Divider(height: 1, indent: 56),
              _DeviceTile(
                device: d,
                isNew: fresh.contains(d.mac),
                busy: _busy.contains(d.mac),
                onApprove: () => _approve(d.mac),
              ),
            ],
          ],
        ),
      ),
    ];
  }
}

/// Points à traiter : constats de Protect qui ne sont pas « ok », le plus grave d'abord.
List<Result> securityIssues(List<Result> results) =>
    results
        .where(
          (r) =>
              r.check == 'protect' &&
              r.labels['kind'] != 'summary' &&
              r.status != Status.ok &&
              !(r.muted && r.status == Status.unknown),
        )
        .toList()
      ..sort((a, b) => b.status.severity.compareTo(a.status.severity));

IconData _kindIcon(String? kind) => switch (kind) {
  'new_device' => Icons.devices_other,
  'arp_spoof' => Icons.gpp_bad_outlined,
  'gateway_change' => Icons.router_outlined,
  'ip_conflict' => Icons.compare_arrows,
  'dhcp' => Icons.dns_outlined,
  'dns' => Icons.travel_explore,
  _ => Icons.shield_outlined,
};

class _Header extends StatelessWidget {
  final List<Result> issues;
  final Result? summary;
  final DateTime? learningUntil;
  final int newDevices;
  const _Header({required this.issues, required this.summary, required this.learningUntil, this.newDevices = 0});

  @override
  Widget build(BuildContext context) {
    final worst = issues.isEmpty ? Status.ok : issues.first.status;
    final learning = learningUntil != null;
    final color = learning && issues.isEmpty ? Vx.accent : worst.color;
    final title = switch ((issues.length, learning)) {
      (0, true) => tr('Apprentissage du réseau'),
      (0, false) => tr('Réseau sous surveillance'),
      (1, _) => tr('1 point à vérifier'),
      (final n, _) => tr('{0} points à vérifier', [n]),
    };
    final sub = learning
        ? tr('Vigix découvre les appareils habituels jusqu\'au {0}. Les alertes commenceront ensuite.', [
            _date(learningUntil!),
          ])
        : [
            summary?.message ?? '',
            if (newDevices > 0)
              newDevices == 1
                  ? tr('1 nouvel appareil aujourd\'hui')
                  : tr('{0} nouveaux appareils aujourd\'hui', [newDevices]),
          ].where((x) => x.isNotEmpty).join(' · ');
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(18),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(18),
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [color.withValues(alpha: 0.18), Vx.panel],
        ),
        border: Border.all(color: color.withValues(alpha: 0.35)),
      ),
      child: Row(
        children: [
          Container(
            width: 52,
            height: 52,
            decoration: BoxDecoration(color: color.withValues(alpha: 0.16), shape: BoxShape.circle),
            child: Icon(
              worst == Status.ok ? (learning ? Icons.radar : Icons.verified_user_outlined) : Icons.gpp_maybe_outlined,
              color: color,
              size: 28,
            ),
          ),
          const SizedBox(width: 16),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(title, style: Theme.of(context).textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w600)),
                if (sub.isNotEmpty) ...[
                  const SizedBox(height: 4),
                  Text(sub, style: const TextStyle(color: Vx.muted, height: 1.35)),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _DeviceTile extends StatelessWidget {
  final ProtectDevice device;
  final bool isNew, busy;
  final VoidCallback onApprove;
  const _DeviceTile({required this.device, required this.isNew, required this.busy, required this.onApprove});

  @override
  Widget build(BuildContext context) {
    final d = device;
    final name = d.vendor.isNotEmpty
        ? d.vendor
        : d.private
        ? tr('Adresse privée')
        : tr('Fabricant inconnu');
    return ListTile(
      leading: Icon(d.private ? Icons.smartphone : Icons.devices_other, color: isNew ? Vx.warning : Vx.muted),
      title: Row(
        children: [
          Flexible(child: Text(name, overflow: TextOverflow.ellipsis)),
          if (isNew) ...[
            const SizedBox(width: 8),
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 1),
              decoration: BoxDecoration(
                color: Vx.warning.withValues(alpha: 0.15),
                borderRadius: BorderRadius.circular(6),
              ),
              child: Text(tr('Nouveau'), style: TextStyle(color: Vx.warning, fontSize: 11)),
            ),
          ],
        ],
      ),
      subtitle: Text(
        tr('{0}  ·  {1}\nArrivé {2} · vu {3}', [d.ip, d.mac, _since(d.first), _since(d.last)]),
        style: const TextStyle(height: 1.4),
      ),
      isThreeLine: true,
      trailing: isNew
          ? IconButton(
              tooltip: tr('C\'est à moi'),
              onPressed: busy ? null : onApprove,
              icon: const Icon(Icons.check_circle_outline),
            )
          : null,
    );
  }
}

class _Notice extends StatelessWidget {
  final IconData icon;
  final String title, text;
  const _Notice({required this.icon, required this.title, required this.text});

  @override
  Widget build(BuildContext context) => Center(
    child: Padding(
      padding: const EdgeInsets.all(32),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 48, color: Vx.accent),
          const SizedBox(height: 16),
          Text(title, style: Theme.of(context).textTheme.titleMedium),
          const SizedBox(height: 8),
          Text(
            text,
            textAlign: TextAlign.center,
            style: const TextStyle(color: Vx.muted, height: 1.4),
          ),
        ],
      ),
    ),
  );
}

String _date(DateTime d) => tr('{0}/{1} à {2}h{3}', [
  d.day.toString().padLeft(2, '0'),
  d.month.toString().padLeft(2, '0'),
  d.hour,
  d.minute.toString().padLeft(2, '0'),
]);

String _since(DateTime t) {
  final d = DateTime.now().difference(t);
  if (d.inMinutes < 2) return tr('à l\'instant');
  if (d.inMinutes < 60) return tr('il y a {0} min', [d.inMinutes]);
  if (d.inHours < 24) return tr('il y a {0} h', [d.inHours]);
  if (d.inDays < 60) return tr('il y a {0} j', [d.inDays]);
  return tr('le {0}/{1}/{2}', [t.day.toString().padLeft(2, '0'), t.month.toString().padLeft(2, '0'), t.year]);
}

/// Alertes en cours sur les journaux (règles du module « journaux »).
/// Nouveaux appareils du jour, signalés pour information.
int newDeviceCount(List<Result> results) =>
    results.where((r) => r.check == 'protect' && r.labels['kind'] == 'new_device' && r.status == Status.ok).length;

List<Result> logIssues(List<Result> results) =>
    results.where((r) => r.check == 'journaux' && r.status != Status.ok && r.status != Status.unknown).toList();
