import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';
import '../site_controller.dart';
import '../topology.dart';
import '../widgets/common.dart';
import '../widgets/item_sheet.dart';
import '../widgets/topology_graph.dart';
import 'flows.dart';
import 'globe.dart';
import 'machines.dart';
import '../i18n.dart';

/// Onglet Carte : vue logique (qui fait quoi) et vue physique (qui est branché où).
class MapView extends StatefulWidget {
  final SiteController ctrl;
  const MapView({super.key, required this.ctrl});

  @override
  State<MapView> createState() => _MapViewState();
}

class _MapViewState extends State<MapView> {
  bool _physical = false;
  bool _world = false; // vue Monde : globe des échanges avec Internet
  bool _list = false; // dessin (par défaut) ou liste
  Map<String, String> _uplinks = {};
  final Set<String> _collapsed = {};
  final Set<String> _flowToggled = {}; // dessin physique : repliés ou dépliés à la main
  bool _uplinksLoaded = false;

  @override
  void initState() {
    super.initState();
    _loadUplinks();
    widget.ctrl.addListener(_retryUplinks);
  }

  @override
  void dispose() {
    widget.ctrl.removeListener(_retryUplinks);
    super.dispose();
  }

  // Hub injoignable à l'ouverture (accès distant qui démarre, réseau mobile) :
  // on réessaie à chaque actualisation réussie du site, au plus toutes les 10 s.
  DateTime _lastTry = DateTime.now();
  void _retryUplinks() {
    if (_uplinksLoaded || widget.ctrl.status == null) return;
    if (DateTime.now().difference(_lastTry) < const Duration(seconds: 10)) return;
    _lastTry = DateTime.now();
    _loadUplinks();
  }

  Future<void> _loadUplinks() async {
    try {
      final u = await widget.ctrl.api.uplinks();
      if (mounted) {
        setState(() {
          _uplinks = u;
          _uplinksLoaded = true;
        });
      }
    } catch (_) {
      // hub injoignable : la vue physique se contente des liens par défaut
    }
  }

  Future<void> _setUplink(MapNode node, String parent) async {
    final messenger = ScaffoldMessenger.of(context);
    try {
      await widget.ctrl.api.setUplink(node.id, parent);
      setState(() {
        if (parent.isEmpty) {
          _uplinks.remove(node.id);
        } else {
          _uplinks[node.id] = parent;
        }
      });
    } on VigixException catch (e) {
      messenger.showSnackBar(SnackBar(content: Text(e.message)));
    }
  }

  /// Carte réorganisée au doigt : appareils déposés sur un équipement, avec « Annuler ».
  Future<void> _plug(List<MapNode> devices, String parent, String parentLabel) async {
    final messenger = ScaffoldMessenger.of(context);
    final before = {for (final d in devices) d.id: _uplinks[d.id] ?? ''};
    for (final d in devices) {
      await _setUplink(d, parent);
    }
    if (!mounted) return;
    final target = parent.isEmpty ? tr('la box') : parentLabel;
    messenger.hideCurrentSnackBar();
    messenger.showSnackBar(
      SnackBar(
        content: Text(
          devices.length == 1
              ? tr('« {0} » branché sur {1}.', [shortLabel(devices.first.label), target])
              : tr('{0} appareils rattachés à {1}.', [devices.length, target]),
        ),
        action: SnackBarAction(
          label: tr('Annuler'),
          onPressed: () async {
            for (final d in devices) {
              await _setUplink(d, before[d.id]!);
            }
          },
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: widget.ctrl,
    builder: (context, _) {
      final ctrl = widget.ctrl;
      final wait = loadingOrError(ctrl.loading, ctrl.status, ctrl.error, ctrl.refresh);
      if (wait != null) return wait;
      final topo = Topology.from(ctrl.status!);
      final root = _physical ? topo.physical(_uplinks) : topo.logical();
      final t = Theme.of(context).textTheme;

      final toolbar = Padding(
        padding: const EdgeInsets.fromLTRB(12, 12, 12, 4),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Expanded(
                  child: SegmentedButton<int>(
                    segments: [
                      ButtonSegment(value: 0, label: Text(tr('Logique'))),
                      ButtonSegment(value: 1, label: Text(tr('Physique'))),
                      ButtonSegment(value: 2, label: Text(tr('Monde'))),
                    ],
                    selected: {_world ? 2 : (_physical ? 1 : 0)},
                    showSelectedIcon: false,
                    onSelectionChanged: (s) => setState(() {
                      _world = s.first == 2;
                      _physical = s.first == 1;
                    }),
                  ),
                ),
                if (!_world) const SizedBox(width: 8),
                if (!_world)
                  IconButton.outlined(
                    tooltip: _list ? tr('Afficher le dessin') : tr('Afficher en liste'),
                    icon: Icon(_list ? Icons.hub_outlined : Icons.format_list_bulleted),
                    onPressed: () => setState(() => _list = !_list),
                  ),
              ],
            ),
            const SizedBox(height: 6),
            if (_world)
              Text(tr('Avec qui ton réseau échange sur Internet, et où.'), style: t.bodySmall)
            else if (_physical && !_list)
              Text(
                tr(
                  'Qui est branché où, et le trafic en direct : chaque point est un échange qui circule. Touche un groupe pour voir ses appareils ou l\'afficher sur la carte ; « Réorganiser » pour rebrancher au doigt.',
                ),
                style: t.bodySmall,
              )
            else
              Text(
                _physical
                    ? tr(
                        'Qui est branché où. Touche un équipement → « Branché sur », ou un groupe pour tous les rattacher d\'un coup. Pointillés roses : Wi-Fi.',
                      )
                    : tr('Tes hôtes et ce qui tourne dessus.'),
                style: t.bodySmall,
              ),
            if (_physical && !_world && !_uplinksLoaded)
              Text(
                tr('Liens enregistrés indisponibles (hub injoignable ou agent à mettre à jour).'),
                style: t.bodySmall,
              ),
            if (!_list && !_physical && !_world)
              Text(
                tr('Touche une VM pour voir ses conteneurs ; glisse et pince pour te déplacer.'),
                style: t.bodySmall,
              ),
          ],
        ),
      );

      if (_world) {
        return Column(
          children: [
            toolbar,
            Expanded(
              child: GlobeView(ctrl: ctrl, topo: topo),
            ),
          ],
        );
      }

      if (_physical && !_list) {
        return Column(
          children: [
            toolbar,
            Expanded(
              child: FlowsView(
                ctrl: ctrl,
                topo: topo,
                uplinks: _uplinks,
                onGroupAssign: (g) => _pickGroupUplink(context, g, topo),
                onPlug: _plug,
                toggled: _flowToggled,
                onToggle: _flowToggle,
                onDeviceTap: (m) => _details(context, m, topo),
                onNodeTap: (n, net) => _details(
                  context,
                  n.node,
                  topo,
                  extra: FlowNodeTraffic(node: n, net: net),
                  flow: n,
                ),
              ),
            ),
          ],
        );
      }

      if (!_list) {
        return Column(
          children: [
            toolbar,
            Expanded(
              child: ClipRect(
                child: TopologyGraph(
                  key: ValueKey(_physical),
                  root: root,
                  isCollapsed: _isCollapsed,
                  showTop: _physical,
                  // VM / LXC : un appui ouvre ou ferme ses conteneurs, un appui long ouvre sa fiche
                  tapToggles: _foldedByDefault,
                  onToggle: _toggle,
                  onTap: (n) => _details(context, n, topo),
                  iconFor: _icon,
                ),
              ),
            ),
          ],
        );
      }

      final rows = <_Row>[];
      _flatten(root, 0, const [], rows);
      return RefreshIndicator(
        onRefresh: () async {
          await Future.wait([ctrl.refresh(), _loadUplinks()]);
        },
        child: ListView(
          padding: const EdgeInsets.fromLTRB(0, 0, 0, 32),
          children: [
            toolbar,
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
              child: Card(
                clipBehavior: Clip.antiAlias,
                child: Column(children: [for (final r in rows) _tile(context, r, topo)]),
              ),
            ),
          ],
        ),
      );
    },
  );

  // Vue logique : les conteneurs d'une VM sont repliés tant qu'on ne l'ouvre pas
  // (c'est ce qui encombrait le cercle). Ailleurs, tout est déplié par défaut.
  bool _foldedByDefault(MapNode n) =>
      !_physical && (n.kind == NodeKind.vm || n.kind == NodeKind.lxc) && n.children.isNotEmpty;

  bool _isCollapsed(MapNode n) => _foldedByDefault(n) != _collapsed.contains(_key(n));

  void _toggle(MapNode n) => setState(() {
    if (!_collapsed.remove(_key(n))) _collapsed.add(_key(n));
  });

  void _flatten(MapNode n, int depth, List<bool> lastFlags, List<_Row> out) {
    out.add(_Row(n, depth, lastFlags));
    if (_isCollapsed(n)) return;
    for (var i = 0; i < n.children.length; i++) {
      _flatten(n.children[i], depth + 1, [...lastFlags, i == n.children.length - 1], out);
    }
  }

  String _key(MapNode n) => '${_physical ? 'p' : 'l'}|${n.kind.name}|${n.id}';

  Widget _tile(BuildContext context, _Row row, Topology topo) {
    final n = row.node;
    final scheme = Theme.of(context).colorScheme;
    final hasKids = n.children.isNotEmpty;
    final collapsed = _isCollapsed(n);
    final w = n.worst;
    final subtitle = [
      n.subtitle,
      if (collapsed && hasKids) tr('{0} élément(s)', [n.size]),
      if (n.guessed) tr('lien supposé'),
    ].where((s) => s.isNotEmpty).join(' · ');

    return InkWell(
      onTap: n.kind == NodeKind.site || n.kind == NodeKind.group ? null : () => _details(context, n, topo),
      child: SizedBox(
        height: subtitle.isEmpty ? 48 : 58,
        child: Row(
          children: [
            SizedBox(
              width: 8.0 + row.depth * 20,
              height: double.infinity,
              child: CustomPaint(painter: _Guides(row.depth, row.lastFlags, scheme.outlineVariant, n.guessed)),
            ),
            Icon(_icon(n), size: 22, color: n.muted ? scheme.outline : scheme.onSurfaceVariant),
            const SizedBox(width: 10),
            Expanded(
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    n.label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      fontWeight: n.kind == NodeKind.group || n.kind == NodeKind.site ? FontWeight.w600 : null,
                    ),
                  ),
                  if (subtitle.isNotEmpty)
                    Text(
                      subtitle,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: Theme.of(context).textTheme.bodySmall
                          ?.copyWith(fontStyle: n.guessed ? FontStyle.italic : null, color: scheme.onSurfaceVariant),
                    ),
                ],
              ),
            ),
            if (n.muted) Icon(Icons.notifications_off_outlined, size: 16, color: scheme.outline),
            if (n.kind != NodeKind.group && n.kind != NodeKind.site || w != Status.ok)
              Padding(padding: const EdgeInsets.symmetric(horizontal: 8), child: StatusDot(w)),
            if (hasKids)
              IconButton(
                visualDensity: VisualDensity.compact,
                tooltip: collapsed ? tr('Déplier') : tr('Replier'),
                icon: Icon(collapsed ? Icons.chevron_right : Icons.expand_more),
                onPressed: () => _toggle(n),
              )
            else
              const SizedBox(width: 12),
          ],
        ),
      ),
    );
  }

  static IconData _icon(MapNode n) => switch (n.kind) {
    NodeKind.site => Icons.public,
    NodeKind.gateway => Icons.router,
    NodeKind.network => n.role.startsWith('Borne') ? Icons.wifi : Icons.settings_ethernet,
    NodeKind.machine => n.virt.isNotEmpty ? Icons.computer_outlined : Icons.dns,
    NodeKind.vm => Icons.desktop_windows_outlined,
    NodeKind.lxc => Icons.inventory_2_outlined,
    NodeKind.container => Icons.view_in_ar_outlined,
    NodeKind.service => n.role == 'Sauvegarde' ? Icons.backup_outlined : Icons.apps_outlined,
    NodeKind.group => Icons.folder_outlined,
    NodeKind.device => _deviceIcon(n.role),
  };

  static IconData _deviceIcon(String role) {
    if (role.startsWith('Téléphone')) return Icons.smartphone;
    if (role.startsWith('Poste')) return Icons.computer;
    if (role.startsWith('Imprimante')) return Icons.print_outlined;
    if (role.startsWith('Caméra')) return Icons.videocam_outlined;
    if (role.startsWith('NAS')) return Icons.storage;
    if (role.startsWith('Carte de gestion')) return Icons.memory;
    if (role.startsWith('Serveur') || role.startsWith('Contrôleur')) return Icons.dns_outlined;
    return Icons.devices_other;
  }

  void _flowToggle(String id) => setState(() => _flowToggled.remove(id) || _flowToggled.add(id));

  Future<void> _details(BuildContext context, MapNode n, Topology topo, {Widget? extra, FlowNode? flow}) {
    final ctrl = widget.ctrl;
    final current = _uplinks[n.id];
    return showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      isScrollControlled: true,
      builder: (ctx) {
        final t = Theme.of(ctx).textTheme;
        Widget line(String k, String v) => v.isEmpty
            ? const SizedBox.shrink()
            : Padding(
                padding: const EdgeInsets.symmetric(vertical: 3),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    SizedBox(width: 96, child: Text(k, style: t.bodySmall)),
                    Expanded(child: SelectableText(v)),
                  ],
                ),
              );
        return SafeArea(
          child: Padding(
            padding: const EdgeInsets.fromLTRB(20, 0, 20, 16),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Icon(_icon(n)),
                    const SizedBox(width: 10),
                    Expanded(child: Text(n.label, style: t.titleMedium)),
                    StatusDot(n.worst, size: 12),
                  ],
                ),
                const SizedBox(height: 12),
                line('Type', tr(n.role)),
                line(tr('Adresse IP'), n.ip),
                line(tr('Adresse MAC'), n.mac),
                line(tr('Fabricant'), n.vendor),
                line(tr('Virtualisé'), n.virt),
                line(tr('État'), n.result?.message ?? n.machine?.link?.message ?? ''),
                if (n.physical)
                  line(
                    tr('Branché sur'),
                    current ?? (n.guessed ? tr('supposé : borne Wi-Fi') : tr('box (par défaut)')),
                  ),
                if (extra != null) ...[const SizedBox(height: 12), extra],
                const SizedBox(height: 12),
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: [
                    if (n.machine != null)
                      FilledButton.tonalIcon(
                        icon: const Icon(Icons.insights_outlined),
                        label: Text(tr('Ouvrir la machine')),
                        onPressed: () {
                          Navigator.pop(ctx);
                          Navigator.of(context).push(
                            MaterialPageRoute<void>(
                              builder: (_) => MachineScreen(machine: n.machine!, ctrl: ctrl),
                            ),
                          );
                        },
                      ),
                    if (n.result != null)
                      OutlinedButton.icon(
                        icon: const Icon(Icons.notifications_outlined),
                        label: Text(tr('Alertes et épingle')),
                        onPressed: () {
                          Navigator.pop(ctx);
                          showItemSheet(context, ctrl, n.result!);
                        },
                      ),
                    if (n.children.isNotEmpty && (flow == null || FlowNetwork.canFold(n)))
                      Builder(
                        builder: (_) {
                          // Dessin physique : le repli est celui du dessin, pas celui de la liste.
                          final folded = flow != null ? flow.folded : _isCollapsed(n);
                          final count = flow != null ? leafCount(n) : n.size;
                          return OutlinedButton.icon(
                            icon: Icon(folded ? Icons.unfold_more : Icons.unfold_less),
                            label: Text(folded ? tr('Déplier ({0})', [count]) : tr('Replier')),
                            onPressed: () {
                              Navigator.pop(ctx);
                              flow != null ? _flowToggle(n.id) : _toggle(n);
                            },
                          );
                        },
                      ),
                    if (n.physical && n.kind != NodeKind.gateway)
                      OutlinedButton.icon(
                        icon: const Icon(Icons.cable),
                        label: Text(tr('Branché sur…')),
                        onPressed: () {
                          Navigator.pop(ctx);
                          _pickUplink(context, n, topo);
                        },
                      ),
                  ],
                ),
              ],
            ),
          ),
        );
      },
    );
  }

  Future<void> _pickUplink(BuildContext context, MapNode n, Topology topo) async {
    final current = _uplinks[n.id] ?? '';
    final choice = await _chooseUplink(context, tr('« {0} » est branché sur', [n.label]), {n.id}, current, topo);
    if (choice != null && choice != current) await _setUplink(n, choice);
  }

  /// Groupe de la carte (ex. « Wi-Fi (10) ») : tous ses appareils sur le même équipement.
  Future<void> _pickGroupUplink(BuildContext context, MapNode group, Topology topo) async {
    final devices = [
      for (final c in group.children)
        if (c.children.isEmpty) c,
    ];
    if (devices.isEmpty) return;
    final messenger = ScaffoldMessenger.of(context);
    final name = group.label.replaceAll(RegExp(r' \(\d+\)$'), '');
    final choice = await _chooseUplink(
      context,
      tr('Les {0} appareils « {1} » sont branchés sur', [devices.length, name]),
      {for (final d in devices) d.id},
      null,
      topo,
    );
    if (choice == null) return;
    for (final d in devices) {
      await _setUplink(d, choice);
    }
    final target = choice.isEmpty
        ? tr('la box')
        : (topo.equipment.where((e) => e.id == choice).firstOrNull?.label ?? choice);
    messenger.showSnackBar(SnackBar(content: Text(tr('{0} appareils rattachés à {1}.', [devices.length, target]))));
  }

  /// Choix de l'équipement de rattachement. [current] null : pas de choix en cours.
  Future<String?> _chooseUplink(
    BuildContext context,
    String title,
    Set<String> exclude,
    String? current,
    Topology topo,
  ) {
    // Équipements réseau en premier : c'est presque toujours sur eux qu'on branche.
    final options = topo.equipment.where((e) => !exclude.contains(e.id)).toList()
      ..sort((a, b) {
        int rank(MapNode x) => x.kind == NodeKind.gateway ? 0 : (x.kind == NodeKind.network ? 1 : 2);
        return rank(a) != rank(b) ? rank(a) - rank(b) : a.label.compareTo(b.label);
      });
    return showModalBottomSheet<String>(
      context: context,
      showDragHandle: true,
      isScrollControlled: true,
      builder: (ctx) => DraggableScrollableSheet(
        expand: false,
        initialChildSize: 0.6,
        builder: (ctx, scroll) => ListView(
          controller: scroll,
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(20, 0, 20, 8),
              child: Text(title, style: Theme.of(ctx).textTheme.titleMedium),
            ),
            RadioGroup<String>(
              groupValue: current,
              onChanged: (v) => Navigator.pop(ctx, v),
              child: Column(
                children: [
                  RadioListTile(value: '', title: Text(tr('Par défaut (la box)'))),
                  for (final o in options)
                    RadioListTile(
                      value: o.id,
                      title: Text(o.label),
                      subtitle: o.subtitle.isEmpty ? null : Text(o.subtitle, maxLines: 1),
                      secondary: Icon(_icon(o)),
                    ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _Row {
  final MapNode node;
  final int depth;
  final List<bool> lastFlags; // pour chaque niveau : dernier enfant de son parent ?
  const _Row(this.node, this.depth, this.lastFlags);
}

/// Traits de l'arborescence (├ └ │).
class _Guides extends CustomPainter {
  final int depth;
  final List<bool> last;
  final Color color;
  final bool dashed;
  _Guides(this.depth, this.last, this.color, this.dashed);

  @override
  void paint(Canvas canvas, Size size) {
    if (depth == 0) return;
    final p = Paint()
      ..color = color
      ..strokeWidth = 1.5;
    final mid = size.height / 2;
    for (var level = 1; level <= depth; level++) {
      final x = 8.0 + (level - 1) * 20 + 11; // sous le centre de l'icône parente
      final isSelf = level == depth;
      final isLast = last[level - 1];
      if (isSelf) {
        canvas.drawLine(Offset(x, 0), Offset(x, isLast ? mid : size.height), p);
        if (dashed) {
          for (var dx = x; dx < x + 7; dx += 4) {
            canvas.drawLine(Offset(dx, mid), Offset(dx + 2, mid), p);
          }
        } else {
          canvas.drawLine(Offset(x, mid), Offset(x + 7, mid), p);
        }
      } else if (!isLast) {
        canvas.drawLine(Offset(x, 0), Offset(x, size.height), p);
      }
    }
  }

  @override
  bool shouldRepaint(_Guides o) => o.depth != depth || o.color != color || o.dashed != dashed || o.last != last;
}
