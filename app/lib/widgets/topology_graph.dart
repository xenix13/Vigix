import 'dart:math';

import 'package:material_ui/material_ui.dart';

import '../models.dart';
import '../theme/palette.dart';
import '../topology.dart';

/// Position d'un élément dans le dessin.
class GraphNode {
  final MapNode node;
  final int depth; // 0 : Internet / site, 1 : box (centre), 2+ : autour
  double x, y; // centre de l'icône
  final double size; // diamètre du disque
  final bool collapsed; // a des enfants masqués
  GraphNode(this.node, this.depth, this.x, this.y, this.size, this.collapsed);
}

/// Lien entre un élément et ce qui est branché dessus.
class GraphEdge {
  final GraphNode from, to;
  final bool wireless;
  GraphEdge(this.from, this.to, this.wireless);

  /// Lien vers un élément en panne (et dont on veut être prévenu).
  bool get down => to.node.status == Status.critical && !to.node.muted;
}

/// Disposition radiale : la box au centre, Internet au-dessus, les équipements
/// en couronnes autour, chaque branche dans un secteur proportionnel à sa taille.
class GraphLayout {
  static const margin = 90.0;
  static const leafArc = 74.0; // place minimale d'un élément sur la couronne extérieure
  static const ring = 150.0; // écart minimal entre couronnes

  final List<GraphNode> nodes = [];
  final List<GraphEdge> edges = [];
  double width = 0, height = 0;
  late GraphNode center;

  GraphLayout(MapNode root, bool Function(MapNode) isCollapsed) {
    bool open(MapNode n) => n.children.isNotEmpty && !isCollapsed(n);
    int leaves(MapNode n) => open(n) ? n.children.fold(0, (s, c) => s + leaves(c)) : 1;

    // Le centre est la box (ou « Réseau local ») ; la racine (Internet, site) va au-dessus.
    final lan = root.children.length == 1 ? root.children.first : root;
    final hasTop = lan != root;
    const start = -90 + 32.0, sweep = 360 - 64.0; // secteur du haut laissé à Internet

    double size(int d) => switch (d) {
      0 => 56,
      1 => 84,
      2 => 56,
      3 => 40,
      _ => 32,
    };

    // 1) Angles : chaque branche reçoit un secteur proportionnel à son nombre d'éléments.
    center = GraphNode(lan, 1, 0, 0, size(1), lan.children.isNotEmpty && isCollapsed(lan));
    nodes.add(center);
    final angle = <GraphNode, double>{};
    void place(GraphNode parent, double from, double span) {
      final n = parent.node;
      if (!open(n)) return;
      var a = from;
      for (final c in n.children) {
        final share = span * leaves(c) / leaves(n);
        final g = GraphNode(c, parent.depth + 1, 0, 0, size(parent.depth + 1), c.children.isNotEmpty && isCollapsed(c));
        angle[g] = (a + share / 2) * pi / 180;
        nodes.add(g);
        edges.add(GraphEdge(parent, g, isWireless(n, c)));
        place(g, a, share);
        a += share;
      }
    }

    place(center, start, sweep);

    // 2) Rayons : chaque couronne assez large pour que ses voisins ne se touchent pas.
    final byDepth = <int, List<double>>{};
    for (final e in angle.entries) {
      byDepth.putIfAbsent(e.key.depth, () => []).add(e.value);
    }
    final radius = <int, double>{1: 0};
    for (var d = 2; byDepth.containsKey(d); d++) {
      final as = byDepth[d]!..sort();
      var gap = sweep * pi / 180;
      for (var i = 1; i < as.length; i++) {
        gap = min(gap, as[i] - as[i - 1]);
      }
      final need = (d == 2 ? 110.0 : leafArc) / max(gap, 0.01);
      radius[d] = max(radius[d - 1]! + ring, min(need, 1600));
    }
    for (final e in angle.entries) {
      final r = radius[e.key.depth]!;
      e.key.x = r * cos(e.value);
      e.key.y = r * sin(e.value);
    }
    if (hasTop) {
      final top = GraphNode(root, 0, 0, -max(170.0, (radius[2] ?? ring) * 0.8), size(0), false);
      nodes.add(top);
      edges.insert(0, GraphEdge(top, center, false));
    }

    // Recadrage : tout en coordonnées positives, avec une marge pour les étiquettes.
    final minX = nodes.map((g) => g.x).reduce(min), maxX = nodes.map((g) => g.x).reduce(max);
    final minY = nodes.map((g) => g.y).reduce(min), maxY = nodes.map((g) => g.y).reduce(max);
    for (final g in nodes) {
      g.x += margin - minX;
      g.y += margin - minY;
    }
    width = maxX - minX + 2 * margin;
    height = maxY - minY + 2 * margin;
  }

  /// Liaison Wi-Fi : appareil mobile, appareil rangé sous une borne, ou lien supposé.
  static bool isWireless(MapNode parent, MapNode child) =>
      child.guessed ||
      parent.role.startsWith('Borne') ||
      child.role.startsWith('Téléphone') ||
      child.role.startsWith('Tablette');
}

/// Carte du réseau dessinée, animée, déplaçable et zoomable.
class TopologyGraph extends StatefulWidget {
  final MapNode root;
  final bool Function(MapNode) isCollapsed;
  final void Function(MapNode) onTap;
  final void Function(MapNode) onToggle;
  final IconData Function(MapNode) iconFor;
  final bool animate;

  const TopologyGraph({
    super.key,
    required this.root,
    required this.isCollapsed,
    required this.onTap,
    required this.onToggle,
    required this.iconFor,
    this.animate = true,
  });

  @override
  State<TopologyGraph> createState() => _TopologyGraphState();
}

class _TopologyGraphState extends State<TopologyGraph> with SingleTickerProviderStateMixin {
  final _ctrl = TransformationController();
  late final AnimationController _flow = AnimationController(vsync: this, duration: const Duration(milliseconds: 1600));
  Size? _fittedFor;

  @override
  void dispose() {
    _ctrl.dispose();
    _flow.dispose();
    super.dispose();
  }

  /// Au premier affichage : la box au centre de l'écran, à une taille lisible.
  void _fit(Size view, GraphLayout l) {
    if (_fittedFor == view) return;
    _fittedFor = view;
    final s = min(1.0, max(0.55, min(view.width / l.width, view.height / l.height)));
    _ctrl.value = Matrix4.identity()
      ..translateByDouble(view.width / 2 - l.center.x * s, view.height / 2 - l.center.y * s, 0, 1)
      ..scaleByDouble(s, s, 1, 1);
  }

  @override
  Widget build(BuildContext context) {
    final layout = GraphLayout(widget.root, widget.isCollapsed);
    final moving = widget.animate && !MediaQuery.of(context).disableAnimations;
    if (moving && !_flow.isAnimating) {
      _flow.repeat();
    } else if (!moving && _flow.isAnimating) {
      _flow.stop();
    }
    return LayoutBuilder(
      builder: (context, box) {
        _fit(box.biggest, layout);
        final w = max(layout.width, box.maxWidth), h = max(layout.height, box.maxHeight);
        final viewer = InteractiveViewer(
          transformationController: _ctrl,
          constrained: false,
          minScale: 0.2,
          maxScale: 2.5,
          boundaryMargin: const EdgeInsets.all(400),
          child: SizedBox(
            width: w,
            height: h,
            child: Stack(
              children: [
                Positioned.fill(child: CustomPaint(painter: _EdgePainter(layout, moving ? _flow : null))),
                for (final g in layout.nodes)
                  Positioned(
                    left: g.x - 66,
                    top: g.y - g.size / 2,
                    width: 132,
                    child: _NodeWidget(
                      g: g,
                      icon: widget.iconFor(g.node),
                      pulse: moving ? _flow : null,
                      onTap: () => widget.onTap(g.node),
                      onToggle: g.node.children.isEmpty ? null : () => widget.onToggle(g.node),
                    ),
                  ),
              ],
            ),
          ),
        );
        // Fond fixe : un halo derrière la carte, qui couvre tout l'écran.
        return DecoratedBox(
          decoration: const BoxDecoration(
            gradient: RadialGradient(radius: 0.8, colors: [Color(0xFF1C1930), Vx.ground]),
          ),
          child: viewer,
        );
      },
    );
  }
}

class _NodeWidget extends StatelessWidget {
  final GraphNode g;
  final IconData icon;
  final Animation<double>? pulse;
  final VoidCallback onTap;
  final VoidCallback? onToggle;
  const _NodeWidget({required this.g, required this.icon, required this.onTap, this.onToggle, this.pulse});

  @override
  Widget build(BuildContext context) {
    final n = g.node;
    final t = Theme.of(context).textTheme;
    final w = n.worst;
    final group = n.kind == NodeKind.group || n.kind == NodeKind.site;
    // Anneau : l'état de l'élément lui-même (un groupe : le pire de son contenu) ;
    // Internet / site : neutre. Sans alerte : grisé, même éteint.
    final own = n.muted || n.kind == NodeKind.site ? Status.ok : (group ? w : n.status);
    final ring = switch (own) {
      Status.critical || Status.warning => own.color,
      _ => n.role.startsWith('Borne') ? Vx.wifi : Vx.accent,
    };
    final down = n.status == Status.critical && !n.muted;
    final big = g.depth <= 1;

    Widget disc = Container(
      width: g.size,
      height: g.size,
      decoration: BoxDecoration(
        color: down ? const Color(0xFF2A1416) : (group ? Vx.raised : const Color(0xFF1B1830)),
        shape: BoxShape.circle,
        border: Border.all(color: n.muted ? Vx.dim : ring, width: big ? 2 : 1.5),
        boxShadow: [
          if (g.depth == 1) BoxShadow(color: Vx.accent.withValues(alpha: 0.35), blurRadius: 30),
          if (g.depth == 1) BoxShadow(color: Vx.accent.withValues(alpha: 0.08), spreadRadius: 6),
        ],
      ),
      child: Icon(icon, size: g.size * 0.46, color: n.muted ? Vx.dim : ring),
    );
    if (down && pulse != null) {
      final p = pulse!;
      disc = AnimatedBuilder(
        animation: p,
        child: disc,
        builder: (_, child) => DecoratedBox(
          decoration: BoxDecoration(
            shape: BoxShape.circle,
            boxShadow: [
              BoxShadow(
                color: Vx.critical.withValues(alpha: 0.5 * (1 - p.value)),
                spreadRadius: 14 * p.value,
              ),
            ],
          ),
          child: child,
        ),
      );
    }

    final caption = _caption(n);
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTap: group ? onToggle : onTap,
      onLongPress: onToggle,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Stack(
            clipBehavior: Clip.none,
            children: [
              disc,
              if (!group && (g.depth >= 2 || w != Status.ok))
                Positioned(
                  right: -1,
                  bottom: -1,
                  child: Container(
                    width: 12,
                    height: 12,
                    decoration: BoxDecoration(
                      color: n.muted && n.status != Status.ok ? Vx.dim : w.color,
                      shape: BoxShape.circle,
                      border: Border.all(color: Vx.ground, width: 2),
                    ),
                  ),
                ),
              if (g.collapsed)
                Positioned(
                  right: -12,
                  top: -6,
                  child: Container(
                    padding: const EdgeInsets.symmetric(horizontal: 5, vertical: 1),
                    decoration: BoxDecoration(color: Vx.accent, borderRadius: BorderRadius.circular(10)),
                    child: Text('+${n.size}', style: t.labelSmall?.copyWith(color: Vx.onAccent)),
                  ),
                ),
            ],
          ),
          const SizedBox(height: 5),
          Text(
            n.label,
            maxLines: 2,
            textAlign: TextAlign.center,
            overflow: TextOverflow.ellipsis,
            style: (big ? t.labelLarge : t.labelMedium)?.copyWith(
              fontWeight: FontWeight.w600,
              height: 1.15,
              color: n.muted ? Vx.muted : Vx.text,
            ),
          ),
          if (caption.isNotEmpty)
            Text(
              caption,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: t.labelSmall?.copyWith(fontSize: 10, color: down ? Vx.critical : Vx.muted),
            ),
        ],
      ),
    );
  }

  static String _caption(MapNode n) {
    if (n.status == Status.critical && !n.muted) return 'en panne';
    if (n.ip.isNotEmpty) return n.ip;
    return '';
  }
}

/// Liens : courbes, câble en bleu-violet avec des points qui circulent,
/// Wi-Fi en pointillés roses qui défilent, lien coupé en pointillés rouges.
class _EdgePainter extends CustomPainter {
  final GraphLayout l;
  final Animation<double>? flow;
  _EdgePainter(this.l, this.flow) : super(repaint: flow);

  @override
  void paint(Canvas canvas, Size size) {
    final c = Offset(l.center.x, l.center.y);
    for (final e in l.edges) {
      final a = Offset(e.from.x, e.from.y), b = Offset(e.to.x, e.to.y);
      // Courbe douce : départ dans l'axe du parent vu depuis le centre, arrivée sur l'élément.
      final path = Path()..moveTo(a.dx, a.dy);
      if (e.from == l.center || e.from.depth == 0) {
        path.lineTo(b.dx, b.dy);
      } else {
        final dir = a - c;
        final k = dir.distance == 0 ? Offset.zero : dir / dir.distance * ((b - a).distance * 0.5);
        final ctrl = a + k;
        path.quadraticBezierTo(ctrl.dx, ctrl.dy, b.dx, b.dy);
      }

      final muted = e.to.node.muted;
      final color = e.down ? Vx.critical : (e.wireless ? Vx.wifi : Vx.accent);
      final trunk = e.from == l.center || e.from.depth == 0;
      final p = Paint()
        ..style = PaintingStyle.stroke
        ..strokeCap = StrokeCap.round
        ..strokeWidth = trunk ? 2.6 : 1.8
        ..color = color.withValues(alpha: muted ? 0.4 : (e.wireless || e.down ? 0.9 : 0.7));

      if (e.wireless || e.down) {
        final dash = e.down ? 2.0 : 5.0, gap = 6.0;
        final shift = e.wireless ? (flow?.value ?? 0) * (dash + gap) : 0.0;
        for (final m in path.computeMetrics()) {
          for (var d = shift - (dash + gap); d < m.length; d += dash + gap) {
            final s0 = max(0.0, d), s1 = min(m.length, d + dash);
            if (s1 > s0) canvas.drawPath(m.extractPath(s0, s1), p);
          }
        }
        continue;
      }
      canvas.drawPath(path, p);
      // Trafic : des points clairs qui avancent le long du câble.
      if (flow != null && !muted) {
        final dot = Paint()..color = Vx.accentGlow.withValues(alpha: 0.9);
        const spacing = 34.0;
        for (final m in path.computeMetrics()) {
          for (var d = flow!.value * spacing; d < m.length; d += spacing) {
            final tg = m.getTangentForOffset(d);
            if (tg != null) canvas.drawCircle(tg.position, trunk ? 2.2 : 1.6, dot);
          }
        }
      }
    }
  }

  @override
  bool shouldRepaint(_EdgePainter o) => o.l != l || o.flow != flow;
}
