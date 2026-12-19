import 'dart:async';
import 'dart:math' as math;
import 'dart:ui' as ui;

import 'package:material_ui/material_ui.dart';

import '../models.dart';
import '../site_controller.dart';
import '../theme/palette.dart';
import '../widgets/common.dart';
import '../topology.dart';
import '../i18n.dart';

/// Couleurs des points : ce qui descend vers les appareils (entrant) et ce qui remonte (sortant).
// Entrant en cyan : seule couleur absente des câbles (violet), du Wi‑Fi (rose) et du sortant (orange).
const flowIn = Color(0xFF3DDCF5);
const flowOut = Color(0xFFFFB86B);

enum FlowDir { both, inbound, outbound }

/// Vue Flux : carte du réseau de haut en bas (Internet, box, switchs, appareils),
/// avec des points qui circulent selon le trafic réel mesuré.
class FlowsView extends StatefulWidget {
  final SiteController ctrl;
  final Topology topo;
  final Map<String, String> uplinks;

  /// Appui sur un équipement (sinon : fiche de trafic simple).
  final void Function(FlowNode node, FlowNetwork net)? onNodeTap;

  /// Fiche d'un groupe : un de ses appareils touché, et « tous les rattacher à… ».
  final void Function(MapNode device)? onDeviceTap;
  final void Function(MapNode group)? onGroupAssign;

  /// Mode réorganiser : [devices] branchés sur l'équipement [parent].
  final Future<void> Function(List<MapNode> devices, String parent, String parentLabel)? onPlug;

  /// Éléments repliés ou dépliés par l'utilisateur (par rapport à leur état par défaut),
  /// partagés avec l'écran Carte pour que sa fiche puisse replier un switch.
  final Set<String>? toggled;
  final ValueChanged<String>? onToggle;
  const FlowsView({
    super.key,
    required this.ctrl,
    required this.topo,
    required this.uplinks,
    this.onNodeTap,
    this.onDeviceTap,
    this.onGroupAssign,
    this.onPlug,
    this.toggled,
    this.onToggle,
  });

  @override
  State<FlowsView> createState() => _FlowsViewState();
}

class _FlowsViewState extends State<FlowsView> with SingleTickerProviderStateMixin {
  FlowView? _view;
  Object? _error;
  Timer? _timer;
  FlowDir _dir = FlowDir.both;
  bool _editing = false;
  FlowNode? _dragging; // appareil saisi (mode réorganiser)
  final Set<String> _own = {}; // repliés ou dépliés par l'utilisateur, sans écran parent
  Set<String> get _open => widget.toggled ?? _own;

  void _flip(String id) {
    if (widget.onToggle != null) {
      widget.onToggle!(id);
    } else {
      setState(() => _own.remove(id) || _own.add(id));
    }
  }

  late final AnimationController _clock = AnimationController(vsync: this, duration: const Duration(seconds: 600));

  @override
  void initState() {
    super.initState();
    _load();
    _timer = Timer.periodic(const Duration(seconds: 3), (_) => _load());
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (MediaQuery.of(context).disableAnimations) {
      _clock.stop();
    } else if (!_clock.isAnimating) {
      _clock.repeat();
    }
  }

  @override
  void dispose() {
    _timer?.cancel();
    _clock.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    if (_dragging != null) return; // pas de nouveau dessin sous le doigt
    try {
      final v = await widget.ctrl.api.flows();
      if (mounted) {
        setState(() {
          _view = v;
          _error = null;
        });
      }
    } catch (e) {
      if (mounted) setState(() => _error = e);
    }
  }

  Widget _editBar(TextTheme t) {
    if (!_editing) {
      return Align(
        alignment: Alignment.centerRight,
        child: TextButton.icon(
          key: const Key('map-edit'),
          icon: const Icon(Icons.edit_outlined, size: 18),
          label: Text(tr('Réorganiser')),
          onPressed: () => setState(() => _editing = true),
        ),
      );
    }
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.fromLTRB(12, 8, 6, 8),
      decoration: BoxDecoration(
        color: const Color(0xFF2B2210),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: Vx.warning.withValues(alpha: 0.6)),
      ),
      child: Row(
        children: [
          const Icon(Icons.open_with, color: Vx.warning, size: 20),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              tr('Maintiens un appareil, un switch ou un groupe, puis dépose-le sur l\'équipement où il est branché.'),
              style: t.bodySmall,
            ),
          ),
          TextButton(
            key: const Key('map-edit-done'),
            onPressed: () => setState(() {
              _editing = false;
              _dragging = null;
            }),
            child: Text(tr('Terminé')),
          ),
        ],
      ),
    );
  }

  Future<void> _drop(FlowNode dragged, FlowNode target) async {
    setState(() => _dragging = null);
    final devices = dragged.node.role == 'groupe'
        ? [
            for (final c in dragged.node.children)
              if (c.role != 'groupe') c,
          ]
        : [dragged.node];
    if (devices.isEmpty) return;
    // Lien explicite, même vers la box : il l'emporte sur celui deviné par le switch (SNMP).
    final parent = target.node.id;
    await widget.onPlug!(devices, parent, shortLabel(target.node.label));
    unawaited(_load());
  }

  @override
  Widget build(BuildContext context) {
    final v = _view;
    final t = Theme.of(context).textTheme;
    final root = widget.topo.physical(widget.uplinks);
    final still = MediaQuery.of(context).disableAnimations;

    return LayoutBuilder(
      builder: (context, outer) {
        // Largeur du dessin : celle de l'écran, moins les marges de la liste et le cadre.
        final FlowNetwork? net = v == null
            ? null
            : FlowNetwork.build(root, widget.topo, v, width: outer.maxWidth - 26, open: _open);
        return ListView(
          padding: const EdgeInsets.fromLTRB(12, 4, 12, 32),
          children: [
            if (v != null) _Kpis(view: v, local: net!.localRate),
            const SizedBox(height: 10),
            SegmentedButton<FlowDir>(
              segments: [
                ButtonSegment(value: FlowDir.both, label: Text(tr('Les deux'))),
                ButtonSegment(value: FlowDir.inbound, label: Text(tr('Entrant'))),
                ButtonSegment(value: FlowDir.outbound, label: Text(tr('Sortant'))),
              ],
              selected: {_dir},
              showSelectedIcon: false,
              onSelectionChanged: (s) => setState(() => _dir = s.first),
            ),
            const SizedBox(height: 10),
            if (_error != null && v == null)
              Padding(padding: const EdgeInsets.symmetric(vertical: 24), child: ErrorText(_error!))
            else if (v == null)
              const Padding(
                padding: EdgeInsets.all(40),
                child: Center(child: CircularProgressIndicator()),
              )
            else ...[
              if (!v.measuring && !_editing) _NoData(view: v),
              if (widget.onPlug != null) _editBar(t),
              LayoutBuilder(
                builder: (context, box) => Container(
                  // hauteur ajustée au dessin (réduit s'il est trop large), 720 au plus : au-delà, on fait glisser
                  height: math.min(720, net!.size.height * math.min(1.0, (box.maxWidth - 2) / net.size.width) + 16),
                  clipBehavior: Clip.antiAlias,
                  decoration: BoxDecoration(
                    gradient: const RadialGradient(
                      center: Alignment(0, -0.7),
                      radius: 1.1,
                      colors: [Color(0xFF1A1830), Color(0xFF121118)],
                    ),
                    borderRadius: BorderRadius.circular(16),
                    border: Border.all(color: Vx.border),
                  ),
                  child: _FlowCanvas(
                    net: net,
                    dir: _dir,
                    clock: _clock,
                    still: still,
                    dragging: _dragging,
                    onDrag: (n) => setState(() => _dragging = n),
                    onDrop: _editing ? _drop : null,
                    onTap: (n) => n.node.role == 'groupe'
                        ? _groupSheet(n, net)
                        : widget.onNodeTap != null
                        ? widget.onNodeTap!(n, net)
                        : _details(n, net),
                  ),
                ),
              ),
              const SizedBox(height: 8),
              const _Legend(),
              if (v.errors.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(top: 8),
                  child: Text(
                    tr('Sans réponse : {0}. Leurs échanges ne sont pas comptés.', [v.errors.keys.join(', ')]),
                    style: t.bodySmall?.copyWith(color: Vx.warning),
                  ),
                ),
              const SizedBox(height: 16),
              Text(tr('Qui parle à qui'), style: t.titleMedium?.copyWith(fontWeight: FontWeight.w600)),
              const SizedBox(height: 4),
              Text(tr('En ce moment, du plus gros au plus petit.'), style: t.bodySmall?.copyWith(color: Vx.muted)),
              const SizedBox(height: 6),
              if (v.pairs.isEmpty) Text(tr('Aucun échange mesuré pour l\'instant.'), style: t.bodyMedium),
              for (final p in v.pairs.take(8)) _PairTile(pair: p, net: net!),
              const SizedBox(height: 16),
              _Sources(view: v),
            ],
          ],
        );
      },
    );
  }

  /// Fiche d'un groupe : déplier ou regrouper, ses appareils (ceux en alerte d'abord).
  void _groupSheet(FlowNode n, FlowNetwork net) {
    final g = n.node;
    final t = Theme.of(context).textTheme;
    final members = [...g.children]
      ..sort((a, b) {
        final d = b.worst.severity - a.worst.severity;
        return d != 0 ? d : a.label.toLowerCase().compareTo(b.label.toLowerCase());
      });
    final alerts = members.where((m) => m.worst != Status.ok).length;
    final foldable = FlowNetwork.canFold(g);
    final open = !n.folded;
    showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      isScrollControlled: true,
      builder: (ctx) => DraggableScrollableSheet(
        expand: false,
        initialChildSize: 0.6,
        builder: (ctx, scroll) => ListView(
          controller: scroll,
          padding: const EdgeInsets.fromLTRB(20, 0, 20, 16),
          children: [
            Text(g.label, style: t.titleLarge?.copyWith(fontWeight: FontWeight.w600)),
            Text(
              alerts == 0 ? tr('Tous en bon état') : tr('{0} en alerte', [alerts]),
              style: t.bodySmall?.copyWith(color: alerts == 0 ? Vx.muted : Vx.warning),
            ),
            const SizedBox(height: 8),
            Row(
              children: [
                _Rate(label: tr('Reçoivent'), value: formatRate(n.rx), color: flowIn),
                const SizedBox(width: 24),
                _Rate(label: tr('Envoient'), value: formatRate(n.tx), color: flowOut),
              ],
            ),
            const SizedBox(height: 12),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                if (foldable)
                  FilledButton.tonalIcon(
                    icon: Icon(open ? Icons.unfold_less : Icons.unfold_more),
                    label: Text(open ? tr('Regrouper sur la carte') : tr('Afficher sur la carte')),
                    onPressed: () {
                      Navigator.pop(ctx);
                      _flip(g.id);
                    },
                  ),
                if (widget.onGroupAssign != null)
                  OutlinedButton.icon(
                    icon: const Icon(Icons.cable),
                    label: Text(tr('Tous branchés sur…')),
                    onPressed: () {
                      Navigator.pop(ctx);
                      widget.onGroupAssign!(g);
                    },
                  ),
              ],
            ),
            const SizedBox(height: 8),
            for (final m in members)
              ListTile(
                contentPadding: EdgeInsets.zero,
                dense: true,
                leading: Icon(flowIcon(m), color: m.worst == Status.ok ? Vx.muted : m.worst.color),
                title: Text(m.label, maxLines: 1, overflow: TextOverflow.ellipsis),
                subtitle: Text(
                  [m.ip, tr(m.role)].where((x) => x.isNotEmpty).join(' · '),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
                trailing: m.worst == Status.ok ? null : Icon(Icons.circle, size: 10, color: m.worst.color),
                onTap: widget.onDeviceTap == null
                    ? null
                    : () {
                        Navigator.pop(ctx);
                        widget.onDeviceTap!(m);
                      },
              ),
          ],
        ),
      ),
    );
  }

  void _details(FlowNode n, FlowNetwork net) {
    final t = Theme.of(context).textTheme;
    final pairs = net.pairsOf(n);
    showModalBottomSheet(
      context: context,
      showDragHandle: true,
      builder: (_) => SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(20, 0, 20, 16),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(n.node.label, style: t.titleLarge?.copyWith(fontWeight: FontWeight.w600)),
              if (n.node.subtitle.isNotEmpty) Text(n.node.subtitle, style: t.bodySmall),
              const SizedBox(height: 12),
              Row(
                children: [
                  _Rate(label: tr('Reçoit'), value: formatRate(n.rx), color: flowIn),
                  const SizedBox(width: 24),
                  _Rate(label: tr('Envoie'), value: formatRate(n.tx), color: flowOut),
                ],
              ),
              const SizedBox(height: 12),
              if (pairs.isEmpty) Text(tr('Pas d\'échange mesuré en ce moment.'), style: t.bodyMedium),
              for (final p in pairs.take(6)) _PairTile(pair: p, net: net),
            ],
          ),
        ),
      ),
    );
  }
}

/// Un équipement de la carte et son trafic.
class FlowNode {
  final MapNode node;
  final FlowNode? parent;
  final int depth;
  final List<FlowNode> children = [];
  Offset pos = Offset.zero;
  // Rangées d'appareils (écran étroit) : couloir vertical à gauche de la grille, et
  // hauteur du passage horizontal au-dessus de la première rangée.
  double? gutter, bus, rail; // rail : barre d'où descend l'appareil (commune à sa rangée)
  double rx = 0, tx = 0; // octets par seconde reçus / envoyés par l'équipement (et ce qu'il héberge)
  double down = 0, up = 0; // sur le lien vers son parent : descendant (entrant) / montant (sortant)
  bool folded = false; // groupe replié : ses appareils sont comptés dedans, pas dessinés
  FlowNode(this.node, this.parent, this.depth);

  double get radius => switch (node.kind) {
    NodeKind.site => 26,
    NodeKind.gateway || NodeKind.network || NodeKind.group => 23,
    NodeKind.machine => 23,
    _ => 18,
  };

  bool get wireless =>
      node.guessed || _wirelessRole(node.role) || (node.kind == NodeKind.group && node.id.endsWith('Wi-Fi'));
  static bool _wirelessRole(String r) {
    final l = r.toLowerCase();
    return l.contains('téléphone') || l.contains('tablette') || l.contains('portable') || l.contains('montre');
  }
}

/// Carte et débits : chaque échange est posé sur le chemin entre ses deux bouts.
class FlowNetwork {
  final FlowNode root;
  final List<FlowNode> nodes = [];
  final Size size;
  final FlowView view;
  final Map<String, FlowNode> _byIp;
  final Topology topo;
  double localRate = 0;

  FlowNetwork._(this.root, this.size, this.view, this._byIp, this.topo);

  static const slot = 92.0;
  static const level = 132.0;
  static const label = 40.0; // place du nom sous chaque équipement

  static const row = 112.0; // hauteur d'une rangée d'appareils

  /// Branche d'un appareil sur la carte : 0 serveurs et infra, 1 postes et objets, 2 Wi-Fi.
  static int category(MapNode m) {
    if (FlowNode._wirelessRole(m.role)) return 2;
    if (m.kind == NodeKind.machine || m.kind == NodeKind.vm || m.kind == NodeKind.lxc) return 0;
    const infra = [
      'serveur',
      'nas',
      'proxmox',
      'hyperviseur',
      'contrôleur',
      'passerelle',
      'routeur',
      'switch',
      'borne',
      'carte de gestion',
      'partage smb',
      'windows (winrm)',
      'home assistant',
      'plex',
      'jellyfin',
      'portainer',
      'broker mqtt',
      'pare-feu',
      'point d\'accès',
      'ilo',
      'idrac',
    ];
    final r = '${m.role} ${m.label}'.toLowerCase();
    return infra.any(r.contains) ? 0 : 1;
  }

  static const _groupNames = ['Serveurs et infra', 'Postes et objets', 'Wi-Fi'];

  /// Sous un même équipement, range les appareils en branches (serveurs, postes,
  /// Wi-Fi) dès qu'il y en a assez et de plusieurs sortes. Les équipements qui
  /// ont eux-mêmes des appareils (switch, borne) restent des branches à part.
  static void _groupLeaves(MapNode m) {
    for (final c in m.children) {
      _groupLeaves(c);
    }
    if (m.kind == NodeKind.group || m.children.any((c) => c.kind == NodeKind.group)) return;
    final leaves = m.children.where((c) => c.children.isEmpty).toList();
    if (leaves.length < 5) return;
    final by = <int, List<MapNode>>{};
    for (final l in leaves) {
      (by[category(l)] ??= []).add(l);
    }
    // Une seule sorte : on ne regroupe que les postes ou le Wi-Fi, quand ils sont nombreux.
    if (by.length < 2 && !(leaves.length > foldOver && !by.containsKey(0))) return;
    final branches = m.children.where((c) => c.children.isNotEmpty).toList();
    m.children
      ..clear()
      ..addAll(branches);
    for (final k in by.keys.toList()..sort()) {
      final list = by[k]!..sort((a, b) => a.label.toLowerCase().compareTo(b.label.toLowerCase()));
      final g = MapNode('${m.id} · ${_groupNames[k]}', NodeKind.group, label: '${tr(_groupNames[k])} (${list.length})');
      g.role = 'groupe';
      g.children.addAll(list);
      m.children.add(g);
    }
  }

  /// Au-delà, les groupes de postes et de Wi-Fi sont repliés en un seul point (dépliables).
  static const foldOver = 6;

  /// Sur un téléphone, tout groupe de plus de 4 appareils est replié d'office : la carte
  /// tient sur l'écran, et un groupe replié prend la couleur de son pire appareil.
  static const foldOverNarrow = 4;

  /// Largeur sous laquelle la carte est dessinée pour un téléphone.
  static const narrowWidth = 600.0;

  /// Tout ce qui a des appareils derrière se replie (groupe, switch, borne), sauf Internet.
  static bool canFold(MapNode m) => m.children.isNotEmpty && m.kind != NodeKind.site;

  static bool foldedByDefault(MapNode g, {bool narrow = false}) =>
      g.kind == NodeKind.group &&
      (narrow
          ? g.children.length > foldOverNarrow
          : g.children.length > foldOver && !g.id.endsWith('Serveurs et infra'));

  static const margin = 14.0; // place du couloir à gauche d'une grille

  /// [width] : largeur disponible. Les appareils d'un même parent qui n'y tiennent pas
  /// côte à côte sont rangés en plusieurs rangées, pour garder des noms lisibles.
  /// [open] : groupes que l'utilisateur a dépliés (les autres grands groupes de postes
  /// et de Wi-Fi restent repliés).
  factory FlowNetwork.build(
    MapNode tree,
    Topology topo,
    FlowView view, {
    double width = double.infinity,
    Set<String> open = const {},
  }) {
    final narrow = width < narrowWidth;
    final all = <FlowNode>[];
    final byId = <String, FlowNode>{};
    FlowNode wrap(MapNode m, FlowNode? parent, int depth) {
      final n = FlowNode(m, parent, depth);
      all.add(n);
      byId[m.id] = n;
      if (canFold(m) && foldedByDefault(m, narrow: narrow) != open.contains(m.id)) {
        n.folded = true;
        void under(MapNode x) {
          for (final c in x.children) {
            byId[c.id] = n; // leur trafic arrive au point replié
            under(c);
          }
        }

        under(m);
        return n;
      }
      for (final c in m.children) {
        n.children.add(wrap(c, n, depth + 1));
      }
      return n;
    }

    _groupLeaves(tree);
    final root = wrap(tree, null, 0);
    final cols = width.isFinite ? math.max(3, ((width - margin) / slot).floor()) : 1 << 30;
    // Placement : feuilles côte à côte, parents au milieu de leurs enfants.
    var cursor = 0.0; // bord gauche de la prochaine place libre
    var bottom = 0.0;
    void place(FlowNode n, double y, int cols) {
      bottom = math.max(bottom, y);
      if (n.children.isEmpty) {
        n.pos = Offset(cursor + slot / 2, y);
        cursor += slot;
        return;
      }
      final leaves = n.children.every((c) => c.children.isEmpty);
      if (leaves && n.children.length > cols) {
        // Grille : `cols` colonnes, couloir à gauche pour les rangées suivantes.
        final left = cursor + margin;
        // Même hauteur de barre pour toute une rangée, quelle que soit la taille des
        // icônes (un switch est plus gros qu'un téléphone) : pas de traits doublés.
        final maxR = n.children.map((c) => c.radius).reduce(math.max);
        final bus = y + level - maxR - 22;
        for (final (i, c) in n.children.indexed) {
          final rowY = y + level + (i ~/ cols) * row;
          c.pos = Offset(left + (i % cols) * slot + slot / 2, rowY);
          c.gutter = left - 4;
          c.bus = bus;
          c.rail = rowY - maxR - 22;
          bottom = math.max(bottom, c.pos.dy);
        }
        cursor = left + cols * slot;
        n.pos = Offset((n.children.first.pos.dx + n.children[cols - 1].pos.dx) / 2, y);
        return;
      }
      // Branches par groupe : la largeur disponible est partagée entre les groupes,
      // au prorata de leur nombre d'appareils (au moins une colonne chacun).
      // Un groupe replié ne prend qu'une place, comme un appareil.
      final groups = n.children.where((c) => c.node.kind == NodeKind.group && !c.folded).toList();
      final share = <FlowNode, int>{};
      if (groups.isNotEmpty && cols < 1 << 20) {
        final others = n.children.length - groups.length;
        final avail = math.max(groups.length, ((cols * slot - groups.length * margin) / slot).floor() - others);
        final total = groups.fold(0, (s, g) => s + g.children.length);
        for (final g in groups) {
          share[g] = math.max(1, (avail * g.children.length / total).round());
        }
        while (share.values.fold(0, (a, b) => a + b) > avail) {
          final big = share.entries.reduce((a, b) => a.value >= b.value ? a : b).key;
          if (share[big]! <= 1) break;
          share[big] = share[big]! - 1;
        }
      }
      for (final c in n.children) {
        place(c, y + level, share[c] ?? cols);
      }
      n.pos = Offset((n.children.first.pos.dx + n.children.last.pos.dx) / 2, y);
    }

    place(root, 40, cols);
    final size = Size(math.max(cursor, slot), bottom + 70);

    final gateway = root.children.isEmpty ? root : root.children.first;
    final byIp = <String, FlowNode>{};
    for (final e in topo.ipOwner.entries) {
      final n = byId[e.value];
      if (n != null) byIp[e.key] = n;
    }
    for (final n in all) {
      if (n.node.ip.isNotEmpty) byIp.putIfAbsent(n.node.ip, () => n);
      if (n.folded) {
        void under(MapNode x) {
          for (final c in x.children) {
            if (c.ip.isNotEmpty) byIp.putIfAbsent(c.ip, () => n);
            under(c);
          }
        }

        under(n.node);
      }
    }
    final net = FlowNetwork._(root, size, view, byIp, topo)..nodes.addAll(all);

    FlowNode locate(String ip) => isPublicIp(ip) ? root : (byIp[ip] ?? gateway);
    List<FlowNode> chain(FlowNode n) => [for (FlowNode? x = n; x != null; x = x.parent) x];

    for (final p in view.pairs) {
      final a = locate(p.a), b = locate(p.b);
      if (!isPublicIp(p.a) && !isPublicIp(p.b)) net.localRate += p.total;
      a.tx += p.ab;
      a.rx += p.ba;
      b.tx += p.ba;
      b.rx += p.ab;
      if (a == b) continue;
      final ca = chain(a), cb = chain(b);
      final common = ca.firstWhere(cb.contains, orElse: () => root);
      // Côté a : a → b remonte (sortant), b → a descend (entrant).
      for (final x in ca.takeWhile((x) => x != common)) {
        x.up += p.ab;
        x.down += p.ba;
      }
      for (final x in cb.takeWhile((x) => x != common)) {
        x.up += p.ba;
        x.down += p.ab;
      }
    }
    return net;
  }

  /// Nom lisible d'une adresse : équipement connu, nom DNS, ou l'adresse.
  String nameOf(String ip) {
    final known = topo.ipName[ip];
    if (known != null) return known;
    final dns = view.names[ip];
    if (dns != null) return _shortDns(dns);
    return ip;
  }

  static String _shortDns(String h) {
    final p = h.split('.');
    if (h.length <= 22 || p.length <= 2) return h; // court : en entier
    return p.sublist(p.length - 2).join('.');
  }

  /// Échanges qui concernent un équipement (et ce qu'il héberge).
  List<FlowPair> pairsOf(FlowNode n) {
    bool mine(String ip) => n == root ? isPublicIp(ip) : _byIp[ip] == n;
    final out = view.pairs.where((p) => mine(p.a) || mine(p.b)).toList()..sort((a, b) => b.total.compareTo(a.total));
    return out;
  }
}

class _FlowCanvas extends StatelessWidget {
  final FlowNetwork net;
  final FlowDir dir;
  final Animation<double> clock;
  final bool still;
  final ValueChanged<FlowNode> onTap;
  // Mode réorganiser (null : lecture seule).
  final FlowNode? dragging;
  final ValueChanged<FlowNode?>? onDrag;
  final void Function(FlowNode dragged, FlowNode target)? onDrop;
  const _FlowCanvas({
    required this.net,
    required this.dir,
    required this.clock,
    required this.still,
    required this.onTap,
    this.dragging,
    this.onDrag,
    this.onDrop,
  });

  bool get editing => onDrop != null;

  /// Peut être déplacé : tout sauf Internet et la box (un groupe déplace tous ses appareils).
  static bool canDrag(FlowNode n) =>
      n.parent != null && n.node.kind != NodeKind.site && n.node.kind != NodeKind.gateway && n.parent!.parent != null;

  /// Peut recevoir [d] : un équipement (box, switch, borne, serveur, appareil), ni lui-même,
  /// ni ce qui est branché derrière lui, ni son équipement actuel.
  static bool canAccept(FlowNode target, FlowNode d) {
    final k = target.node.kind;
    if (k == NodeKind.site || k == NodeKind.group || target.node.role == 'groupe') return false;
    if (target.node.id == d.node.id) return false;
    final here = d.parent;
    if (here != null && here.node.id == target.node.id) return false;
    // ce qui est sous le groupe d'un équipement est déjà sur lui
    if (here != null && here.node.role == 'groupe' && here.parent?.node.id == target.node.id) return false;
    final below = <String>{};
    void walk(MapNode m) {
      for (final c in m.children) {
        below.add(c.id);
        walk(c);
      }
    }

    walk(d.node);
    return !below.contains(target.node.id);
  }

  @override
  Widget build(BuildContext context) {
    final size = net.size;
    return LayoutBuilder(
      builder: (context, box) {
        final fit = math.min(1.0, box.maxWidth / size.width);
        return InteractiveViewer(
          constrained: false,
          minScale: 0.3,
          maxScale: 2.5,
          boundaryMargin: const EdgeInsets.all(200),
          child: SizedBox(
            width: math.max(size.width * fit, box.maxWidth),
            height: math.max(size.height * fit, box.maxHeight),
            child: Align(
              alignment: Alignment.topCenter,
              child: SizedBox(
                width: size.width * fit,
                height: size.height * fit,
                child: FittedBox(
                  child: SizedBox(
                    width: size.width,
                    height: size.height,
                    child: Stack(
                      clipBehavior: Clip.none,
                      children: [
                        Positioned.fill(
                          child: RepaintBoundary(
                            child: CustomPaint(painter: _CablesPainter(net, highlight: dragging)),
                          ),
                        ),
                        Positioned.fill(
                          child: RepaintBoundary(
                            child: CustomPaint(painter: _LinksPainter(net, dir, clock, still || editing)),
                          ),
                        ),
                        for (final n in net.nodes)
                          _NodeWidget(
                            key: ValueKey(n.node.id),
                            node: n,
                            onTap: () => onTap(n),
                            draggable: editing && canDrag(n),
                            accepts: editing ? (d) => canAccept(n, d) : null,
                            onDrop: editing ? (d) => onDrop!(d, n) : null,
                            onDrag: onDrag,
                          ),
                      ],
                    ),
                  ),
                ),
              ),
            ),
          ),
        );
      },
    );
  }
}

/// Câble d'un appareil vers son parent : une courbe souple qui part vers le bas et
/// arrive par le haut. Sur un écran étroit, les rangées du dessous passent par le
/// couloir de gauche avant de rejoindre leur appareil.
Path _link(FlowNode n) {
  final p = n.parent!;
  final a = Offset(p.pos.dx, p.pos.dy + p.radius + FlowNetwork.label); // sous le nom du parent
  final b = Offset(n.pos.dx, n.pos.dy - n.radius - 3);
  final path = Path()..moveTo(a.dx, a.dy);
  final gutter = n.gutter, bus = n.bus;
  if (gutter != null && bus != null && _rail(n) > bus) {
    final top = Offset(gutter, bus + 10), bottom = Offset(gutter, _rail(n) - 8);
    _curve(path, a, top);
    path.lineTo(bottom.dx, bottom.dy);
    _curve(path, bottom, b);
    return path;
  }
  _curve(path, a, b);
  return path;
}

/// Courbe en S entre deux points, verticale aux deux bouts.
void _curve(Path path, Offset a, Offset b) {
  final k = math.max(10.0, (b.dy - a.dy).abs() * 0.6);
  path.cubicTo(a.dx, a.dy + k, b.dx, b.dy - k, b.dx, b.dy);
}

/// Hauteur de la barre d'où descend un appareil de grille (première rangée : le bus).
double _rail(FlowNode n) => n.rail ?? n.bus!;

/// Câbles, dessinés une fois (pas à chaque image de l'animation) : un seul tracé par
/// style, pour que les tronçons communs ne s'épaississent pas, avec un léger halo.
class _CablesPainter extends CustomPainter {
  final FlowNetwork net;
  final FlowNode? highlight; // mode réorganiser : câble de l'appareil saisi
  _CablesPainter(this.net, {this.highlight});

  @override
  void paint(Canvas canvas, Size size) {
    final paths = <(bool, bool), Path>{}; // (Wi-Fi, lien principal) → tracé
    for (final n in net.nodes) {
      if (n.parent == null) continue;
      (paths[(n.wireless, n.depth == 1)] ??= Path()).addPath(_link(n), Offset.zero);
    }
    for (final e in paths.entries) {
      final (wifi, main) = e.key;
      final color = wifi ? Vx.wifi : Vx.accent;
      final width = main ? 3.0 : 2.2;
      final path = wifi ? _dashed(e.value) : e.value;
      canvas.drawPath(
        path,
        Paint()
          ..style = PaintingStyle.stroke
          ..strokeCap = StrokeCap.round
          ..strokeWidth = width + 5
          ..color = color.withValues(alpha: 0.10)
          ..maskFilter = const MaskFilter.blur(BlurStyle.normal, 3),
      );
      canvas.drawPath(
        path,
        Paint()
          ..style = PaintingStyle.stroke
          ..strokeCap = StrokeCap.round
          ..strokeJoin = StrokeJoin.round
          ..strokeWidth = width
          ..color = color.withValues(alpha: wifi ? 0.6 : 0.5),
      );
    }
    final h = highlight;
    if (h != null && h.parent != null) {
      canvas.drawPath(
        _link(h),
        Paint()
          ..style = PaintingStyle.stroke
          ..strokeCap = StrokeCap.round
          ..strokeWidth = 3.5
          ..color = Vx.warning.withValues(alpha: 0.8),
      );
    }
  }

  static Path _dashed(Path p) {
    final out = Path();
    for (final m in p.computeMetrics()) {
      for (var d = 0.0; d < m.length; d += 11) {
        out.addPath(m.extractPath(d, math.min(d + 5, m.length)), Offset.zero);
      }
    }
    return out;
  }

  @override
  bool shouldRepaint(_CablesPainter old) => old.net != net || old.highlight != highlight;
}

final _particles = Expando<_Particles>('points des flux');

/// Moteur des points : un « couloir » par lien et par sens.
class _Particles {
  final _lanes = <String, FlowLane>{};
  final _seen = <String>{};
  double? _last;
  double dt = 0; // secondes depuis l'image précédente

  void tick(double t) {
    final l = _last;
    // L'horloge repart de zéro toutes les 10 min ; on borne aussi les longs arrêts.
    dt = l == null || t < l ? 0 : math.min(t - l, 0.1);
    _last = t;
    _seen.clear();
  }

  FlowLane lane(String id) {
    _seen.add(id);
    return _lanes[id] ??= FlowLane();
  }

  /// Oublie les liens disparus de la carte (une fois leurs points arrivés).
  void sweep() => _lanes.removeWhere((k, v) => !_seen.contains(k) && v.dots.isEmpty);
}

/// Un sens d'un lien : points en route et débit affiché.
class FlowLane {
  final dots = <double>[]; // avancement de 0 (départ) à 1 (arrivée)
  double shown = 0; // débit affiché : monte tout de suite, redescend en douceur
  double _acc = 0;
  double _idle = 0; // secondes sans aucun débit

  void update(double rate, double dt, double length) {
    // Baisse progressive : un relevé un peu creux ne coupe pas le flux d'un coup ;
    // après 2 s sans rien, plus aucun nouveau point.
    _idle = rate > 0 ? 0 : _idle + dt;
    shown = rate >= shown ? rate : (_idle > 2 ? 0 : math.max(rate, shown * math.exp(-dt / 1.5)));
    final travel = length / _LinksPainter.speed; // secondes pour parcourir le lien
    for (var i = 0; i < dots.length; i++) {
      dots[i] += dt / travel;
    }
    dots.removeWhere((u) => u >= 1);
    final mbps = shown * 8 / 1e6;
    if (mbps < 0.02) {
      _acc = 0;
      return;
    }
    // Plus de débit = plus de points en même temps sur le lien.
    final count = math.max(1, math.min(10, (math.sqrt(mbps) * 1.3).round()));
    final every = travel / count;
    _acc += dt;
    if (dots.isEmpty && _acc < every) _acc = every; // premier point sans attendre
    while (_acc >= every) {
      _acc -= every;
      dots.add(_acc / travel); // déjà un peu avancé s'il aurait dû partir plus tôt
    }
  }
}

class _LinksPainter extends CustomPainter {
  final FlowNetwork net;
  final FlowDir dir;
  final Animation<double> clock;
  final bool still;
  _LinksPainter(this.net, this.dir, this.clock, this.still) : super(repaint: clock);

  static const speed = 120.0; // px par seconde

  /// Points en route, propres à cette carte (gardés d'une image à l'autre).
  _Particles get parts => _particles[clock] ??= _Particles();

  @override
  void paint(Canvas canvas, Size size) {
    final t = clock.value * 600;
    parts.tick(t);
    for (final n in net.nodes) {
      if (n.parent == null) continue;
      if (still) continue;
      final path = _link(n);
      final metric = path.computeMetrics().firstOrNull;
      if (metric == null || metric.length < 4) continue;
      final id = n.node.id;
      // Le sens masqué ne crée plus de points, mais ceux en route finissent leur trajet.
      _lane(canvas, metric, parts.lane('$id↓'), dir != FlowDir.outbound ? n.down : 0, false, flowIn, flowIn);
      _lane(
        canvas,
        metric,
        parts.lane('$id↑'),
        dir != FlowDir.inbound ? n.up : 0,
        true,
        flowOut,
        const Color(0xFFFF9646),
      );
    }
    parts.sweep();
  }

  /// Points d'un sens d'un lien : créés au rythme du débit, ils vont jusqu'au bout
  /// même si le flux s'arrête (rien ne disparaît d'un coup).
  void _lane(Canvas c, ui.PathMetric m, FlowLane lane, double rate, bool reverse, Color color, Color glow) {
    lane.update(rate, parts.dt, m.length);
    if (lane.dots.isEmpty) return;
    final mbps = lane.shown * 8 / 1e6;
    final r = mbps < 1 ? 2.0 : (mbps < 20 ? 2.6 : 3.2);
    final glowPaint = Paint()
      ..color = glow.withValues(alpha: 0.55)
      ..maskFilter = const MaskFilter.blur(BlurStyle.normal, 4);
    final ring = Paint()..color = const Color(0xFF0F0E13);
    final dot = Paint()..color = color;
    for (final u in lane.dots) {
      final p = m.getTangentForOffset((reverse ? 1 - u : u) * m.length)?.position;
      if (p == null) continue;
      c.drawCircle(p, r + 2.5, glowPaint);
      c.drawCircle(p, r + 1.2, ring);
      c.drawCircle(p, r, dot);
    }
  }

  @override
  bool shouldRepaint(_LinksPainter old) => old.net != net || old.dir != dir || old.still != still;
}

class _NodeWidget extends StatelessWidget {
  final FlowNode node;
  final VoidCallback onTap;
  // Mode réorganiser : appareil qu'on peut saisir, équipement où on peut le déposer.
  final bool draggable;
  final bool Function(FlowNode dragged)? accepts;
  final void Function(FlowNode dragged)? onDrop;
  final ValueChanged<FlowNode?>? onDrag;
  const _NodeWidget({
    super.key,
    required this.node,
    required this.onTap,
    this.draggable = false,
    this.accepts,
    this.onDrop,
    this.onDrag,
  });

  @override
  Widget build(BuildContext context) {
    final r = node.radius;
    Widget child = _body(context, false);
    if (accepts != null) {
      child = DragTarget<FlowNode>(
        onWillAcceptWithDetails: (d) => accepts!(d.data),
        onAcceptWithDetails: (d) => onDrop?.call(d.data),
        builder: (context, candidates, _) => _body(context, candidates.isNotEmpty),
      );
    }
    if (draggable) {
      child = LongPressDraggable<FlowNode>(
        data: node,
        delay: const Duration(milliseconds: 250),
        hapticFeedbackOnStart: true,
        onDragStarted: () => onDrag?.call(node),
        onDragEnd: (_) => onDrag?.call(null),
        feedback: Material(
          color: Colors.transparent,
          child: Container(
            width: r * 2 + 8,
            height: r * 2 + 8,
            decoration: BoxDecoration(
              color: const Color(0xFF2B2210),
              borderRadius: BorderRadius.circular(14),
              border: Border.all(color: Vx.warning, width: 2),
              boxShadow: const [BoxShadow(color: Colors.black54, blurRadius: 12, offset: Offset(0, 6))],
            ),
            child: Icon(flowIcon(node.node), color: Vx.warning),
          ),
        ),
        childWhenDragging: Opacity(opacity: 0.35, child: child),
        child: child,
      );
    }
    return Positioned(left: node.pos.dx - 46, top: node.pos.dy - r, width: 92, child: child);
  }

  Widget _body(BuildContext context, bool hover) {
    final n = node.node;
    final r = node.radius;
    // État propre à l'équipement (pas celui de tout ce qui est branché derrière).
    var w = n.muted ? Status.ok : n.status;
    if (n.kind == NodeKind.machine && n.inherited.severity > w.severity) w = n.inherited;
    if (n.kind == NodeKind.site) w = Status.ok;
    if (node.folded) w = n.worst; // groupe replié : un appareil en alerte doit se voir
    final (Color border, Color bg) = switch (n.kind) {
      _ when w == Status.critical => (Vx.critical, const Color(0xFF2E1517)),
      _ when w == Status.warning => (Vx.warning, const Color(0xFF2B2210)),
      NodeKind.site || NodeKind.gateway || NodeKind.network || NodeKind.group => (Vx.accent, const Color(0xFF1E1B30)),
      NodeKind.machine => (Vx.ok, const Color(0xFF132018)),
      _ when node.wireless || n.role.startsWith('Borne') => (Vx.wifi, const Color(0xFF2A1621)),
      _ => (const Color(0xFF3A3746), const Color(0xFF1B1A22)),
    };
    final t = Theme.of(context).textTheme;
    final traffic = n.kind != NodeKind.site && node.rx + node.tx > 2500; // plus de 20 kb/s
    return Semantics(
      button: true,
      label: tr('{0}, reçoit {1}, envoie {2}', [n.label, formatRate(node.rx), formatRate(node.tx)]),
      child: GestureDetector(
        onTap: onTap,
        behavior: HitTestBehavior.opaque,
        child: Column(
          children: [
            Container(
              width: r * 2,
              height: r * 2,
              decoration: BoxDecoration(
                color: bg,
                shape: n.kind == NodeKind.site || n.role.startsWith('Borne') ? BoxShape.circle : BoxShape.rectangle,
                borderRadius: n.kind == NodeKind.site || n.role.startsWith('Borne')
                    ? null
                    : BorderRadius.circular(r > 20 ? 12 : 9),
                border: Border.all(color: hover ? Vx.warning : border, width: hover ? 3 : 1.5),
                boxShadow: hover ? [BoxShadow(color: Vx.warning.withValues(alpha: 0.5), blurRadius: 14)] : null,
              ),
              child: node.folded
                  ? Stack(
                      clipBehavior: Clip.none,
                      alignment: Alignment.center,
                      children: [
                        Icon(flowIcon(n), size: 22, color: border),
                        Positioned(
                          right: -9,
                          bottom: -9,
                          child: Container(
                            padding: const EdgeInsets.symmetric(horizontal: 5, vertical: 1),
                            decoration: BoxDecoration(color: border, borderRadius: BorderRadius.circular(9)),
                            child: Text(
                              '${leafCount(n)}',
                              style: const TextStyle(
                                fontSize: 10,
                                fontWeight: FontWeight.w700,
                                color: Color(0xFF121118),
                              ),
                            ),
                          ),
                        ),
                      ],
                    )
                  : Icon(flowIcon(n), size: r > 20 ? 22 : 16, color: n.kind == NodeKind.device ? Vx.text : border),
            ),
            const SizedBox(height: 5),
            Text(
              shortLabel(n.label),
              maxLines: 2,
              textAlign: TextAlign.center,
              overflow: TextOverflow.ellipsis,
              style: t.labelSmall?.copyWith(fontWeight: FontWeight.w600, height: 1.15),
            ),
            if (traffic)
              Text(
                node.rx >= node.tx ? '↓ ${formatRate(node.rx)}' : '↑ ${formatRate(node.tx)}',
                style: t.labelSmall?.copyWith(fontSize: 10, color: node.rx >= node.tx ? flowIn : flowOut),
              ),
          ],
        ),
      ),
    );
  }
}

IconData flowIcon(MapNode n) {
  final r = n.role.toLowerCase();
  return switch (n.kind) {
    NodeKind.site => Icons.cloud_outlined,
    NodeKind.gateway => Icons.router_outlined,
    NodeKind.machine => Icons.dns_outlined,
    NodeKind.group when n.id.endsWith('Wi-Fi') => Icons.wifi,
    NodeKind.group when n.id.endsWith('Serveurs et infra') => Icons.dns_outlined,
    NodeKind.group => Icons.devices_other,
    _ when r.contains('borne') => Icons.wifi,
    _ when r.contains('switch') => Icons.settings_ethernet,
    _ when r.contains('nas') => Icons.storage_outlined,
    _ when r.contains('téléphone') || r.contains('tablette') => Icons.smartphone,
    _ when r.contains('poste') || r.contains('pc') => Icons.desktop_windows_outlined,
    _ when r.contains('imprimante') => Icons.print_outlined,
    _ when r.contains('caméra') => Icons.videocam_outlined,
    _ when r.contains('tv') || r.contains('télé') => Icons.tv,
    _ when r.contains('gestion') => Icons.developer_board,
    _ when r.contains('dns') => Icons.dns_outlined,
    _ => Icons.devices_other,
  };
}

class _Kpis extends StatelessWidget {
  final FlowView view;
  final double local;
  const _Kpis({required this.view, required this.local});

  @override
  Widget build(BuildContext context) {
    Widget tile(String label, String value, Color color) => Expanded(
      child: Container(
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 10),
        decoration: BoxDecoration(
          color: Vx.panel,
          borderRadius: BorderRadius.circular(14),
          border: Border.all(color: Vx.border),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(label, style: Theme.of(context).textTheme.labelSmall?.copyWith(color: Vx.muted)),
            const SizedBox(height: 2),
            FittedBox(
              fit: BoxFit.scaleDown,
              alignment: Alignment.centerLeft,
              child: Text(
                value,
                style: Theme.of(context).textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w700, color: color),
              ),
            ),
          ],
        ),
      ),
    );
    return Row(
      spacing: 8,
      children: [
        tile(tr('Internet ↓'), formatRate(view.wanIn), flowIn),
        tile(tr('Internet ↑'), formatRate(view.wanOut), flowOut),
        tile('Local', formatRate(local), Vx.text),
      ],
    );
  }
}

class _Legend extends StatelessWidget {
  const _Legend();

  @override
  Widget build(BuildContext context) {
    final s = Theme.of(context).textTheme.bodySmall?.copyWith(color: Vx.muted);
    Widget dot(Color c) => Container(
      width: 8,
      height: 8,
      decoration: BoxDecoration(color: c, shape: BoxShape.circle),
    );
    return Wrap(
      spacing: 14,
      runSpacing: 4,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: [
        Row(
          mainAxisSize: MainAxisSize.min,
          spacing: 6,
          children: [
            dot(flowIn),
            Text(tr('Entrant'), style: s),
          ],
        ),
        Row(
          mainAxisSize: MainAxisSize.min,
          spacing: 6,
          children: [
            dot(flowOut),
            Text(tr('Sortant'), style: s),
          ],
        ),
        Text(tr('Plus de points = plus de débit · pointillés roses : Wi-Fi'), style: s),
      ],
    );
  }
}

class _Rate extends StatelessWidget {
  final String label, value;
  final Color color;
  const _Rate({required this.label, required this.value, required this.color});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(label, style: t.labelSmall?.copyWith(color: Vx.muted)),
        Text(
          value,
          style: t.titleMedium?.copyWith(color: color, fontWeight: FontWeight.w700),
        ),
      ],
    );
  }
}

String portName(int port) => switch (port) {
  22 => 'SSH',
  53 => 'DNS',
  80 => 'Web',
  443 => tr('Web sécurisé'),
  445 => tr('Partage de fichiers'),
  3389 => tr('Bureau à distance'),
  8006 => 'Proxmox',
  9100 => tr('Impression'),
  32400 => 'Plex',
  8096 => 'Jellyfin',
  1194 || 51820 => 'VPN',
  _ => port > 0 ? 'port $port' : '',
};

class _PairTile extends StatelessWidget {
  final FlowPair pair;
  final FlowNetwork net;
  const _PairTile({required this.pair, required this.net});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    // Côté local à gauche, Internet à droite.
    var p = pair;
    if (isPublicIp(p.a) && !isPublicIp(p.b)) p = FlowPair(p.b, p.a, p.ba, p.ab, port: p.port);
    final what = [portName(p.port), if (isPublicIp(p.b)) 'Internet'].where((s) => s.isNotEmpty).join(' · ');
    return Container(
      padding: const EdgeInsets.symmetric(vertical: 9),
      decoration: const BoxDecoration(
        border: Border(top: BorderSide(color: Vx.border)),
      ),
      child: Row(
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  '${net.nameOf(p.a)}  ⇄  ${net.nameOf(p.b)}',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: t.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
                ),
                if (what.isNotEmpty) Text(what, style: t.bodySmall?.copyWith(color: Vx.muted)),
              ],
            ),
          ),
          const SizedBox(width: 8),
          Column(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              Text('↓ ${formatRate(p.ba)}', style: t.labelMedium?.copyWith(color: flowIn)),
              Text('↑ ${formatRate(p.ab)}', style: t.labelMedium?.copyWith(color: flowOut)),
            ],
          ),
        ],
      ),
    );
  }
}

class _NoData extends StatelessWidget {
  final FlowView view;
  const _NoData({required this.view});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    return Container(
      margin: const EdgeInsets.only(bottom: 10),
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: Vx.accentBg,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: Vx.accentLine),
      ),
      child: Text(
        tr(
          'Aucun échange mesuré pour l\'instant. Les agents Linux mesurent leurs propres échanges ; pour voir tout le réseau, fais envoyer NetFlow ou IPFIX par ta passerelle vers le hub (UDP 2055, réglage flows → netflow dans sa configuration).',
        ),
        style: t.bodySmall,
      ),
    );
  }
}

class _Sources extends StatelessWidget {
  final FlowView view;
  const _Sources({required this.view});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    if (view.sources.isEmpty) return const SizedBox.shrink();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(tr('Mesuré par'), style: t.labelLarge?.copyWith(color: Vx.muted)),
        const SizedBox(height: 4),
        for (final s in view.sources)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 2),
            child: Text(
              '• ${s.name}${s.note.isNotEmpty ? ' — ${s.note}' : (s.last == null ? tr(' — rien reçu') : '')}',
              style: t.bodySmall?.copyWith(color: s.note.isNotEmpty ? Vx.warning : null),
            ),
          ),
      ],
    );
  }
}

/// Trafic d'un équipement : ce qu'il reçoit, envoie, et avec qui (fiche de la carte physique).
class FlowNodeTraffic extends StatelessWidget {
  final FlowNode node;
  final FlowNetwork net;
  const FlowNodeTraffic({super.key, required this.node, required this.net});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final pairs = net.pairsOf(node);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(tr('Trafic en ce moment'), style: t.labelLarge?.copyWith(color: Vx.muted)),
        const SizedBox(height: 6),
        Row(
          children: [
            _Rate(label: tr('Reçoit'), value: formatRate(node.rx), color: flowIn),
            const SizedBox(width: 24),
            _Rate(label: tr('Envoie'), value: formatRate(node.tx), color: flowOut),
          ],
        ),
        for (final p in pairs.take(4)) _PairTile(pair: p, net: net),
      ],
    );
  }
}

/// Appareils derrière un élément replié (les groupes eux-mêmes ne comptent pas).
int leafCount(MapNode m) =>
    m.children.fold(0, (s, c) => s + (c.kind == NodeKind.group ? leafCount(c) : 1 + leafCount(c)));

final _localSuffix = RegExp(
  r'\.(home\.arpa|home|lan|local|localdomain|internal|intra|box|fritz\.box|domain|corp|priv)$',
  caseSensitive: false,
);

/// Nom court pour le dessin : sans le domaine local que la box ajoute à tous les noms
/// (« nas.home » → « nas »). Le nom complet reste dans la fiche.
String shortLabel(String label) {
  final s = label.replaceFirst(_localSuffix, '');
  return s.isEmpty ? label : s;
}
