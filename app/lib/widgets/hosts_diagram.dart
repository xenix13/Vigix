import 'dart:math';

import 'package:material_ui/material_ui.dart';

import '../models.dart';
import '../theme/palette.dart';
import '../topology.dart';

/// Vue logique : chaque hôte en bloc, avec ses VM / LXC en tuiles et leurs
/// conteneurs en pastilles. Lisible même avec beaucoup de services.
class HostsDiagram extends StatelessWidget {
  final MapNode root;
  final void Function(MapNode) onTap;
  final IconData Function(MapNode) iconFor;
  const HostsDiagram({super.key, required this.root, required this.onTap, required this.iconFor});

  @override
  Widget build(BuildContext context) {
    final hosts = root.children;
    if (hosts.isEmpty) {
      return const Center(
        child: Padding(
          padding: EdgeInsets.all(32),
          child: Text('Aucun hôte : installe un agent Vigix sur tes serveurs.', textAlign: TextAlign.center),
        ),
      );
    }
    return ListView.separated(
      padding: const EdgeInsets.fromLTRB(12, 4, 12, 32),
      itemCount: hosts.length,
      separatorBuilder: (_, _) => const SizedBox(height: 12),
      itemBuilder: (_, i) => _HostCard(host: hosts[i], onTap: onTap, iconFor: iconFor),
    );
  }
}

class _HostCard extends StatelessWidget {
  final MapNode host;
  final void Function(MapNode) onTap;
  final IconData Function(MapNode) iconFor;
  const _HostCard({required this.host, required this.onTap, required this.iconFor});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final guests = host.children.where((c) => c.kind == NodeKind.vm || c.kind == NodeKind.lxc).toList();
    final containers = host.children.where((c) => c.kind == NodeKind.container).toList();
    final own = host.muted ? Status.ok : host.status;
    final m = host.machine;
    final disk = m?.results
        .where((r) => r.check == 'resources' && r.unit == '%' && !const {'cpu', 'ram'}.contains(r.shortTarget))
        .map((r) => r.value ?? 0)
        .fold<double?>(null, (a, b) => a == null ? b : max(a, b));

    return Container(
      decoration: BoxDecoration(
        color: Vx.panel,
        borderRadius: BorderRadius.circular(18),
        border: Border.all(color: host.worst == Status.ok ? Vx.border : host.worst.color.withValues(alpha: 0.45)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          InkWell(
            borderRadius: const BorderRadius.vertical(top: Radius.circular(18)),
            onTap: () => onTap(host),
            child: Padding(
              padding: const EdgeInsets.fromLTRB(14, 14, 10, 10),
              child: Row(
                children: [
                  Container(
                    width: 46,
                    height: 46,
                    decoration: BoxDecoration(
                      color: const Color(0xFF1B1830),
                      borderRadius: BorderRadius.circular(13),
                      border: Border.all(color: own == Status.ok ? Vx.accent : own.color, width: 1.5),
                    ),
                    child: Icon(iconFor(host), color: own == Status.ok ? Vx.accent : own.color, size: 24),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(host.label, style: t.titleMedium?.copyWith(fontWeight: FontWeight.w700)),
                        Text(
                          host.subtitle.isEmpty ? (host.result?.message ?? '') : host.subtitle,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: t.bodySmall?.copyWith(color: Vx.muted),
                        ),
                      ],
                    ),
                  ),
                  _Dot(host.worst, muted: host.muted),
                  const Icon(Icons.chevron_right, color: Vx.dim),
                ],
              ),
            ),
          ),
          if (m != null)
            Padding(
              padding: const EdgeInsets.fromLTRB(14, 0, 14, 12),
              child: Row(
                children: [
                  _Bar('CPU', m.resource('cpu')),
                  const SizedBox(width: 12),
                  _Bar('RAM', m.resource('ram')),
                  const SizedBox(width: 12),
                  _Bar('Disque', disk),
                ],
              ),
            ),
          if (guests.isNotEmpty) ...[
            _Section('Machines virtuelles et LXC · ${guests.length}'),
            Padding(
              padding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
              child: LayoutBuilder(
                builder: (context, box) {
                  final cols = box.maxWidth > 560 ? 3 : 2;
                  final w = (box.maxWidth - 8 * (cols - 1)) / cols;
                  return Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: [
                      for (final g in guests)
                        SizedBox(
                          width: w,
                          child: _GuestTile(guest: g, onTap: onTap),
                        ),
                    ],
                  );
                },
              ),
            ),
          ],
          if (containers.isNotEmpty) ...[
            _Section('Conteneurs · ${containers.length}'),
            Padding(padding: const EdgeInsets.fromLTRB(12, 0, 12, 14), child: _Chips(containers, onTap)),
          ],
        ],
      ),
    );
  }
}

class _GuestTile extends StatelessWidget {
  final MapNode guest;
  final void Function(MapNode) onTap;
  const _GuestTile({required this.guest, required this.onTap});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final kids = guest.children.where((c) => c.kind == NodeKind.container).toList();
    final name = guest.label.replaceFirst(RegExp(r'^(VM|LXC) '), '');
    final w = guest.worst;
    return Material(
      color: Vx.sunken,
      borderRadius: BorderRadius.circular(12),
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: () => onTap(guest),
        child: Container(
          padding: const EdgeInsets.fromLTRB(10, 9, 10, 9),
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(12),
            border: Border.all(color: w == Status.ok || guest.muted ? Vx.border : w.color.withValues(alpha: 0.6)),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Container(
                    padding: const EdgeInsets.symmetric(horizontal: 5, vertical: 1),
                    decoration: BoxDecoration(color: Vx.accentBg, borderRadius: BorderRadius.circular(5)),
                    child: Text(
                      guest.kind == NodeKind.lxc ? 'LXC' : 'VM',
                      style: t.labelSmall?.copyWith(color: Vx.accentSoft, fontWeight: FontWeight.w700, fontSize: 10),
                    ),
                  ),
                  const Spacer(),
                  _Dot(w, muted: guest.muted, size: 9),
                ],
              ),
              const SizedBox(height: 6),
              Text(
                name,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: t.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
              ),
              Text(
                [if (guest.ip.isNotEmpty) guest.ip, if (guest.machine != null) 'agent Vigix'].join(' · '),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: t.labelSmall?.copyWith(color: Vx.muted),
              ),
              if (kids.isNotEmpty) ...[
                const SizedBox(height: 7),
                Row(
                  children: [
                    for (final k in kids.take(10))
                      Padding(
                        padding: const EdgeInsets.only(right: 3),
                        child: _Dot(k.worst, muted: k.muted, size: 7),
                      ),
                    const SizedBox(width: 4),
                    Text('${kids.length} cont.', style: t.labelSmall?.copyWith(color: Vx.muted, fontSize: 10)),
                  ],
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _Chips extends StatelessWidget {
  final List<MapNode> items;
  final void Function(MapNode) onTap;
  const _Chips(this.items, this.onTap);

  @override
  Widget build(BuildContext context) => Wrap(
    spacing: 6,
    runSpacing: 6,
    children: [
      for (final c in items)
        ActionChip(
          visualDensity: VisualDensity.compact,
          backgroundColor: Vx.sunken,
          side: BorderSide(color: c.worst == Status.ok || c.muted ? Vx.border : c.worst.color),
          avatar: _Dot(c.worst, muted: c.muted, size: 8),
          label: Text(c.label, style: const TextStyle(fontSize: 12)),
          onPressed: () => onTap(c),
        ),
    ],
  );
}

class _Section extends StatelessWidget {
  final String title;
  const _Section(this.title);

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(14, 4, 14, 8),
    child: Text(
      title.toUpperCase(),
      style: Theme.of(context).textTheme.labelSmall
          ?.copyWith(color: Vx.muted, letterSpacing: 0.8, fontWeight: FontWeight.w600),
    ),
  );
}

class _Bar extends StatelessWidget {
  final String label;
  final double? value;
  const _Bar(this.label, this.value);

  @override
  Widget build(BuildContext context) {
    final v = value;
    final c = v == null ? Vx.dim : (v >= 90 ? Vx.critical : (v >= 80 ? Vx.warning : Vx.accent));
    final t = Theme.of(context).textTheme;
    return Expanded(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Text(label, style: t.labelSmall?.copyWith(color: Vx.muted)),
              const Spacer(),
              Text(
                v == null ? '—' : '${v.round()} %',
                style: t.labelSmall?.copyWith(color: v != null && v >= 80 ? c : Vx.text, fontWeight: FontWeight.w600),
              ),
            ],
          ),
          const SizedBox(height: 4),
          ClipRRect(
            borderRadius: BorderRadius.circular(3),
            child: LinearProgressIndicator(
              value: (v ?? 0) / 100,
              minHeight: 5,
              backgroundColor: Vx.track,
              valueColor: AlwaysStoppedAnimation(c),
            ),
          ),
        ],
      ),
    );
  }
}

class _Dot extends StatelessWidget {
  final Status status;
  final bool muted;
  final double size;
  const _Dot(this.status, {this.muted = false, this.size = 11});

  @override
  Widget build(BuildContext context) => Container(
    width: size,
    height: size,
    margin: EdgeInsets.symmetric(horizontal: size > 9 ? 6 : 0),
    decoration: BoxDecoration(color: muted ? Vx.dim : status.color, shape: BoxShape.circle),
  );
}
