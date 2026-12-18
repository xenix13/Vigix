import 'package:material_ui/material_ui.dart';

import '../models.dart';
import '../site_controller.dart';
import '../widgets/charts.dart';
import '../widgets/common.dart';
import '../widgets/item_sheet.dart';
import '../i18n.dart';

/// Onglet Appareils : appareils du réseau surveillés (box, borne, NAS, imprimante...).
class DevicesView extends StatefulWidget {
  final SiteController ctrl;
  const DevicesView({super.key, required this.ctrl});

  @override
  State<DevicesView> createState() => _DevicesViewState();
}

class _DevicesViewState extends State<DevicesView> {
  String _query = '';
  bool _problemsOnly = false;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: widget.ctrl,
    builder: (context, _) {
      final ctrl = widget.ctrl;
      final wait = loadingOrError(ctrl.loading, ctrl.status, ctrl.error, ctrl.refresh);
      if (wait != null) return wait;
      final all = ctrl.devices;
      final down = all.where((d) => d.status != Status.ok).length;
      final shown = all.where((d) {
        if (_problemsOnly && d.status == Status.ok) return false;
        final q = _query.toLowerCase();
        return q.isEmpty ||
            d.shortTarget.toLowerCase().contains(q) ||
            (d.labels['address'] ?? '').contains(q) ||
            (d.labels['role'] ?? '').toLowerCase().contains(q);
      }).toList();

      if (all.isEmpty) {
        return Center(
          child: Padding(
            padding: EdgeInsets.all(32),
            child: Text(
              tr('Aucun appareil surveillé.\nSur le hub : « vigix discover » puis ajoute des cibles dans vigix.yaml.'),
              textAlign: TextAlign.center,
            ),
          ),
        );
      }

      return RefreshIndicator(
        onRefresh: ctrl.refresh,
        child: ListView(
          padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
          children: [
            TextField(
              decoration: InputDecoration(
                hintText: tr('Rechercher un appareil, une adresse, un type…'),
                prefixIcon: const Icon(Icons.search),
                filled: true,
                border: OutlineInputBorder(borderRadius: BorderRadius.circular(28), borderSide: BorderSide.none),
                contentPadding: const EdgeInsets.symmetric(vertical: 0),
              ),
              onChanged: (v) => setState(() => _query = v),
            ),
            const SizedBox(height: 12),
            Wrap(
              spacing: 8,
              children: [
                ChoiceChip(
                  label: Text(tr('Tous ({0})', [all.length])),
                  selected: !_problemsOnly,
                  onSelected: (_) => setState(() => _problemsOnly = false),
                ),
                ChoiceChip(
                  label: Text(tr('Hors ligne ou dégradés ({0})', [down])),
                  selected: _problemsOnly,
                  onSelected: (_) => setState(() => _problemsOnly = true),
                ),
              ],
            ),
            const SizedBox(height: 12),
            if (shown.isEmpty)
              Padding(
                padding: EdgeInsets.all(24),
                child: Text(tr('Aucun appareil ne correspond.'), textAlign: TextAlign.center),
              )
            else
              Card(
                child: Column(
                  children: [for (final d in shown) _DeviceTile(device: d, ctrl: ctrl)],
                ),
              ),
          ],
        ),
      );
    },
  );
}

class _DeviceTile extends StatelessWidget {
  final Result device;
  final SiteController ctrl;
  const _DeviceTile({required this.device, required this.ctrl});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final latency = ctrl.recentSeries('-', 'cible', device.shortTarget);
    final role = device.labels['role'];
    final address = device.labels['address'];
    final iconColor = device.muted && device.status != Status.ok ? Status.unknown.color : device.status.color;
    return ListTile(
      onTap: () => showItemSheet(context, ctrl, device),
      leading: Icon(device.status.icon, color: iconColor),
      title: Text(device.shortTarget),
      subtitle: Text(
        [if (role != null && role.isNotEmpty) role, ?address].join(' · ') +
            (device.status == Status.ok ? '' : '\n${device.message}'),
      ),
      isThreeLine: device.status != Status.ok,
      trailing: SizedBox(
        width: 92,
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          crossAxisAlignment: CrossAxisAlignment.end,
          children: [
            Text(
              device.status == Status.ok && device.value != null
                  ? formatValue(device.value!, 'ms')
                  : device.status.label,
              style: t.labelMedium?.copyWith(color: device.status == Status.ok ? null : device.status.color),
            ),
            if ((latency?.points.length ?? 0) >= 2)
              SizedBox(
                height: 20,
                width: 92,
                child: Sparkline(points: latency!.points, color: Theme.of(context).colorScheme.primary),
              ),
          ],
        ),
      ),
    );
  }
}
