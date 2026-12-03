import '../screens/logs.dart';
import '../screens/security.dart';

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
              const SizedBox(height: 12),
              const Divider(),
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                secondary: Icon(_alert ? Icons.notifications_active_outlined : Icons.notifications_off_outlined),
                title: const Text('Recevoir des alertes'),
                subtitle: Text(
                  _alert
                      ? 'Une panne de cet élément t\'est envoyée et apparaît dans « À traiter ».'
                      : 'Toujours surveillé et affiché, mais jamais d\'alerte (pratique pour un téléphone ou un PC).',
                ),
                value: _alert,
                onChanged: _saving ? null : _setAlert,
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
