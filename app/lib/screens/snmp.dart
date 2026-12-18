import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';
import '../widgets/common.dart';
import '../i18n.dart';

String bpsLabel(double v) {
  if (v >= 1e9) return '${decimal((v / 1e9), 1)} Gb/s';
  if (v >= 1e6) return '${(v / 1e6).toStringAsFixed(0)} Mb/s';
  if (v >= 1e3) return '${(v / 1e3).toStringAsFixed(0)} kb/s';
  return '${v.toStringAsFixed(0)} b/s';
}

String _speed(int mbps) => mbps >= 1000 ? '${mbps ~/ 1000} G' : '$mbps M';

String _uptime(int s) {
  final d = Duration(seconds: s);
  if (d.inDays >= 2) return '${d.inDays} jours';
  if (d.inHours >= 1) return '${d.inHours} h';
  return '${d.inMinutes} min';
}

/// Ports d'un équipement interrogé en SNMP : état, débit, appareils branchés.
class SnmpScreen extends StatefulWidget {
  final VigixApi api;
  final String target;
  const SnmpScreen({super.key, required this.api, required this.target});

  @override
  State<SnmpScreen> createState() => _SnmpScreenState();
}

class _SnmpScreenState extends State<SnmpScreen> {
  late Future<List<SnmpDevice>> _future = widget.api.snmp(target: widget.target);
  bool _all = false; // ports inactifs compris

  Future<void> _reload() async {
    setState(() => _future = widget.api.snmp(target: widget.target));
    await _future.catchError((_) => <SnmpDevice>[]);
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: Text(trTarget(widget.target))),
    body: FutureBuilder<List<SnmpDevice>>(
      future: _future,
      builder: (context, snap) {
        if (snap.hasError) return ErrorView(error: snap.error, onRetry: _reload);
        if (!snap.hasData) return const Center(child: CircularProgressIndicator());
        if (snap.data!.isEmpty) {
          return Center(
            child: Padding(
              padding: EdgeInsets.all(32),
              child: Text(tr('Première lecture SNMP en cours : reviens dans une minute.'), textAlign: TextAlign.center),
            ),
          );
        }
        final d = snap.data!.first;
        final t = Theme.of(context).textTheme;
        final ports = d.ports.where((p) => _all || p.up).toList();
        final up = d.ports.where((p) => p.up).length;
        return RefreshIndicator(
          onRefresh: _reload,
          child: ListView(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
            children: [
              if (d.error.isNotEmpty) ErrorText(d.error),
              if (d.name.isNotEmpty) Text(d.name, style: t.titleMedium),
              if (d.descr.isNotEmpty) Text(d.descr, style: t.bodySmall),
              if (d.uptimeS > 0) Text(tr('En marche depuis {0}', [_uptime(d.uptimeS)]), style: t.bodySmall),
              const SizedBox(height: 8),
              Row(
                children: [
                  Expanded(child: Text(tr('{0} ports actifs sur {1}', [up, d.ports.length]), style: t.titleSmall)),
                  FilterChip(
                    key: const Key('snmp-all'),
                    label: Text(tr('Ports inactifs')),
                    selected: _all,
                    onSelected: (v) => setState(() => _all = v),
                  ),
                ],
              ),
              const SizedBox(height: 4),
              for (final p in ports) _PortTile(port: p),
            ],
          ),
        );
      },
    ),
  );
}

class _PortTile extends StatelessWidget {
  final SnmpPort port;
  const _PortTile({required this.port});

  @override
  Widget build(BuildContext context) {
    final p = port;
    final t = Theme.of(context).textTheme;
    final status = !p.admin
        ? Status.unknown
        : !p.up
        ? Status.unknown
        : p.errors > 0 || p.load >= .9
        ? Status.warning
        : Status.ok;
    final who = p.devices.isNotEmpty
        ? p.devices.join(', ')
        : p.macs.length > 3
        ? tr('{0} appareils (switch ou borne derrière)', [p.macs.length])
        : p.macs.isNotEmpty
        ? tr('{0} appareil{1} inconnu{2}', [p.macs.length, p.macs.length > 1 ? 's' : '', p.macs.length > 1 ? 's' : ''])
        : '';
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                StatusDot(status),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    [p.name, if (p.alias.isNotEmpty) p.alias].join(' · '),
                    style: const TextStyle(fontWeight: FontWeight.w600),
                  ),
                ),
                Text(
                  !p.admin
                      ? tr('désactivé')
                      : (p.up ? (p.speedMbps > 0 ? _speed(p.speedMbps) : 'actif') : tr('débranché')),
                  style: t.bodySmall,
                ),
              ],
            ),
            if (p.up) ...[
              const SizedBox(height: 6),
              Text('↓ ${bpsLabel(p.inBps)}   ↑ ${bpsLabel(p.outBps)}', style: t.bodyMedium),
              const SizedBox(height: 4),
              ClipRRect(
                borderRadius: BorderRadius.circular(3),
                child: LinearProgressIndicator(value: p.load, minHeight: 5, color: status.color),
              ),
            ],
            if (p.errors > 0) ...[
              const SizedBox(height: 4),
              Text(
                tr('{0} erreur(s) depuis la dernière lecture', [p.errors]),
                style: TextStyle(color: Status.warning.color),
              ),
            ],
            if (who.isNotEmpty) ...[const SizedBox(height: 4), Text(who, style: t.bodySmall)],
          ],
        ),
      ),
    );
  }
}

/// Activer le SNMP sur un appareil : v2c (communauté) ou v3 (utilisateur, mots de passe).
Future<bool> showSnmpDialog(BuildContext context, VigixApi api, String target) async =>
    await showDialog<bool>(
      context: context,
      builder: (_) => _SnmpDialog(api: api, target: target),
    ) ??
    false;

class _SnmpDialog extends StatefulWidget {
  final VigixApi api;
  final String target;
  const _SnmpDialog({required this.api, required this.target});

  @override
  State<_SnmpDialog> createState() => _SnmpDialogState();
}

class _SnmpDialogState extends State<_SnmpDialog> {
  bool _v3 = false;
  final _community = TextEditingController(text: 'public');
  final _user = TextEditingController();
  final _auth = TextEditingController();
  final _priv = TextEditingController();
  String _authProto = 'SHA';
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    for (final c in [_community, _user, _auth, _priv]) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _save() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await widget.api.setSnmp(
        widget.target,
        _v3
            ? {
                'version': '3',
                'user': _user.text.trim(),
                'auth_proto': _authProto,
                'auth_pass': _auth.text,
                'priv_pass': _priv.text,
              }
            : {'version': '2c', 'community': _community.text.trim()},
      );
      if (mounted) Navigator.pop(context, true);
    } catch (e) {
      setState(() {
        _busy = false;
        _error = e is VigixException ? e.message : '$e';
      });
    }
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: Text(tr('Activer le SNMP')),
    content: SingleChildScrollView(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            tr(
              'Lecture seule : état et débit de chaque port, erreurs, redémarrages, et appareils branchés sur chaque port (placés tout seuls sur la carte). Active d\'abord le SNMP sur l\'équipement lui-même.',
            ),
            style: TextStyle(fontSize: 13),
          ),
          const SizedBox(height: 12),
          SegmentedButton<bool>(
            segments: const [
              ButtonSegment(value: false, label: Text('v2c')),
              ButtonSegment(value: true, label: Text('v3')),
            ],
            selected: {_v3},
            onSelectionChanged: (v) => setState(() => _v3 = v.first),
          ),
          const SizedBox(height: 8),
          if (!_v3)
            TextField(
              key: const Key('snmp-community'),
              controller: _community,
              decoration: InputDecoration(labelText: tr('Communauté (lecture seule)')),
            )
          else ...[
            TextField(
              key: const Key('snmp-user'),
              controller: _user,
              decoration: InputDecoration(labelText: tr('Utilisateur')),
            ),
            DropdownButtonFormField<String>(
              initialValue: _authProto,
              decoration: InputDecoration(labelText: tr('Authentification')),
              items: const [
                DropdownMenuItem(value: 'SHA', child: Text('SHA')),
                DropdownMenuItem(value: 'SHA256', child: Text('SHA-256')),
                DropdownMenuItem(value: 'MD5', child: Text('MD5')),
              ],
              onChanged: (v) => setState(() => _authProto = v ?? 'SHA'),
            ),
            TextField(
              controller: _auth,
              obscureText: true,
              decoration: InputDecoration(labelText: tr('Mot de passe d\'authentification')),
            ),
            TextField(
              controller: _priv,
              obscureText: true,
              decoration: InputDecoration(labelText: tr('Mot de passe de chiffrement (AES, facultatif)')),
            ),
          ],
          if (_error != null) ...[const SizedBox(height: 8), ErrorText(_error!)],
        ],
      ),
    ),
    actions: [
      TextButton(onPressed: _busy ? null : () => Navigator.pop(context, false), child: Text(tr('Annuler'))),
      FilledButton(key: const Key('snmp-save'), onPressed: _busy ? null : _save, child: Text(tr('Activer'))),
    ],
  );
}
