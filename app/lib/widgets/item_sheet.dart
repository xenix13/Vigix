import '../screens/logs.dart';
import '../screens/history.dart';
import '../screens/security.dart';
import '../screens/snmp.dart';

import 'package:material_ui/material_ui.dart';

import '../models.dart';
import '../site_controller.dart';
import 'charts.dart';
import 'common.dart';

/// Fiche d'un élément : état, alertes on/off, épinglage sur l'accueil.
Future<void> showItemSheet(BuildContext context, SiteController ctrl, Result r) {
  return showModalBottomSheet(
    context: context,
    showDragHandle: true,
    isScrollControlled: true,
    builder: (_) => _ItemSheet(ctrl: ctrl, result: r),
  );
}

class _ItemSheet extends StatefulWidget {
  final SiteController ctrl;
  final Result result;
  const _ItemSheet({required this.ctrl, required this.result});

  @override
  State<_ItemSheet> createState() => _ItemSheetState();
}

class _ItemSheetState extends State<_ItemSheet> {
  late bool _alert = !widget.result.muted;
  bool _saving = false;

  Future<void> _setAlert(bool v) async {
    setState(() {
      _alert = v;
      _saving = true;
    });
    try {
      await widget.ctrl.setAlert(widget.result, v);
    } catch (e) {
      if (!mounted) return;
      setState(() => _alert = !v);
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('$e')));
    }
    if (mounted) setState(() => _saving = false);
  }

  @override
  Widget build(BuildContext context) {
    final r = widget.result;
    final t = Theme.of(context).textTheme;
    final hub = widget.ctrl.status?.host ?? '';
    final origin = r.check == 'cible' ? 'Appareil du réseau' : r.agentOr(hub);
    return ListenableBuilder(
      listenable: widget.ctrl,
      builder: (context, _) => SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(20, 0, 20, 16),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Icon(r.status.icon, color: r.status.color, size: 32),
                  const SizedBox(width: 14),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(r.shortTarget, style: t.titleLarge?.copyWith(fontWeight: FontWeight.w600)),
                        Text('$origin · ${moduleName(r.check)}', style: t.bodySmall),
                      ],
                    ),
                  ),
                  if (r.value != null)
                    Text(
                      formatValue(r.value!, r.unit),
                      style: t.titleLarge?.copyWith(color: levelColor(context, r.value, r.unit)),
                    ),
                ],
              ),
              const SizedBox(height: 12),
              Text(r.message, style: t.bodyMedium),
              if (r.check == 'protect') ...[
                const SizedBox(height: 8),
                Align(
                  alignment: Alignment.centerLeft,
                  child: FilledButton.tonalIcon(
                    icon: const Icon(Icons.shield_outlined, size: 18),
                    label: const Text('Ouvrir Sécurité'),
                    onPressed: () =>
                        Navigator.of(context)
                            .push(MaterialPageRoute(builder: (_) => SecurityScreen(site: widget.ctrl.site))),
                  ),
                ),
              ],
              if (r.check == 'journaux') ...[
                const SizedBox(height: 8),
                Align(
                  alignment: Alignment.centerLeft,
                  child: FilledButton.tonalIcon(
                    icon: const Icon(Icons.receipt_long_outlined, size: 18),
                    label: const Text('Voir les lignes'),
                    onPressed: () => Navigator.of(context).push(
                      MaterialPageRoute(
                        builder: (_) => LogsScreen(
                          site: widget.ctrl.site,
                          query: r.labels['query'],
                          hosts: [...?r.labels['hosts']?.split(',').where((h) => h.isNotEmpty)],
                        ),
                      ),
                    ),
                  ),
                ),
              ],
              if (r.check == 'cible' || r.check == 'snmp') ...[
                const SizedBox(height: 8),
                if (r.check == 'snmp' || r.labels['snmp'] == 'on')
                  Wrap(
                    spacing: 8,
                    children: [
                      FilledButton.tonalIcon(
                        key: const Key('snmp-ports'),
                        icon: const Icon(Icons.settings_ethernet, size: 18),
                        label: const Text('Ports (SNMP)'),
                        onPressed: () => Navigator.of(context).push(
                          MaterialPageRoute(
                            builder: (_) => SnmpScreen(api: widget.ctrl.api, target: r.shortTarget),
                          ),
                        ),
                      ),
                      TextButton(
                        onPressed: () async {
                          final messenger = ScaffoldMessenger.of(context);
                          try {
                            await widget.ctrl.api.disableSnmp(r.shortTarget);
                            await widget.ctrl.refresh();
                            messenger.showSnackBar(const SnackBar(content: Text('SNMP désactivé.')));
                          } catch (e) {
                            messenger.showSnackBar(SnackBar(content: Text('$e')));
                          }
                        },
                        child: const Text('Désactiver le SNMP'),
                      ),
                    ],
                  )
                else
                  Align(
                    alignment: Alignment.centerLeft,
                    child: OutlinedButton.icon(
                      key: const Key('snmp-enable'),
                      icon: const Icon(Icons.settings_ethernet, size: 18),
                      label: const Text('Activer le SNMP (switch, routeur, borne)'),
                      onPressed: () async {
                        if (await showSnmpDialog(context, widget.ctrl.api, r.shortTarget)) {
                          await widget.ctrl.refresh();
                        }
                      },
                    ),
                  ),
              ],
              const SizedBox(height: 12),
              const Divider(),
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                secondary: Icon(_alert ? Icons.notifications_active_outlined : Icons.notifications_off_outlined),
                title: const Text('Surveiller : alertes et diagnostic'),
                subtitle: Text(
                  _alert ? 'Une panne t\'est envoyée, apparaît dans « À traiter », le Diagnostic et l\'Historique.' : 'Seulement affiché : ni alerte, ni diagnostic, ni historique (pratique pour un poste ou un téléphone).',
                ),
                value: _alert,
                onChanged: _saving ? null : _setAlert,
              ),
              ListTile(
                key: const Key('item-history'),
                contentPadding: EdgeInsets.zero,
                leading: const Icon(Icons.history),
                title: const Text('Historique de cet élément'),
                subtitle: const Text('Coupures et alertes des 90 derniers jours'),
                trailing: const Icon(Icons.chevron_right),
                onTap: () => Navigator.of(context).push(
                  MaterialPageRoute(
                    builder: (_) => HistoryScreen(api: widget.ctrl.api, target: r.target, title: r.shortTarget),
                  ),
                ),
              ),
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                secondary: const Icon(Icons.push_pin_outlined),
                title: const Text('Épingler sur l\'accueil'),
                subtitle: const Text('Affiché en tête de l\'accueil, avec sa valeur et sa courbe.'),
                value: widget.ctrl.isPinned(r),
                onChanged: (_) => widget.ctrl.togglePin(r),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Personnalisation de l'accueil : sections visibles.
Future<void> showCustomizeSheet(BuildContext context, SiteController ctrl) {
  const sections = {
    'indicateurs': ('Indicateurs', 'Nombre de machines et d\'appareils en ligne'),
    'epingles': ('Épinglés', 'Les éléments que tu as épinglés'),
    'a_traiter': ('À traiter', 'Problèmes qui déclenchent des alertes'),
    'historique': ('Historique', 'Derniers incidents : coupures et alertes, avec leurs heures'),
    'machines': ('Hôtes', 'Cartes des hôtes avec CPU et RAM'),
  };
  return showModalBottomSheet(
    context: context,
    showDragHandle: true,
    builder: (_) => ListenableBuilder(
      listenable: ctrl,
      builder: (context, _) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(
              title: Text('Personnaliser l\'accueil', style: Theme.of(context).textTheme.titleMedium),
              subtitle: const Text(
                'Astuce : appuie sur n\'importe quel élément pour l\'épingler ou couper ses alertes.',
              ),
            ),
            for (final e in sections.entries)
              SwitchListTile(
                title: Text(e.value.$1),
                subtitle: Text(e.value.$2),
                value: ctrl.sectionVisible(e.key),
                onChanged: (_) => ctrl.toggleSection(e.key),
              ),
            const SizedBox(height: 8),
          ],
        ),
      ),
    ),
  );
}
