import 'dart:math';

import 'package:material_ui/material_ui.dart';

import '../models.dart';
import '../topology.dart';

/// Position d'un élément dans le dessin.
class GraphNode {
  final MapNode node;
  final int depth;
  final double x, y; // centre de l'icône
  final bool collapsed; // a des enfants masqués
  GraphNode(this.node, this.depth, this.x, this.y, this.collapsed);
}

/// Lien entre un élément et ce qui est branché dessus.
class GraphEdge {
  final GraphNode from, to;
  final bool wireless;
  GraphEdge(this.from, this.to, this.wireless);
}

/// Disposition en arbre de gauche à droite, comme la topologie UniFi :
/// une colonne par niveau, chaque feuille sur sa ligne, les parents centrés
/// sur leurs enfants.
class GraphLayout {
  static const colWidth = 170.0;
  static const rowHeight = 92.0;
  static const margin = 70.0;

  final List<GraphNode> nodes = [];
  final List<GraphEdge> edges = [];
  double width = 0, height = 0;

  GraphLayout(MapNode root, bool Function(MapNode) isCollapsed) {
    var nextRow = 0;
    GraphNode place(MapNode n, int depth) {
      final collapsed = n.children.isNotEmpty && isCollapsed(n);
      final kids = collapsed ? const <MapNode>[] : n.children;
      final placed = [for (final c in kids) place(c, depth + 1)];
      final y = placed.isEmpty ? margin + (nextRow++) * rowHeight : (placed.first.y + placed.last.y) / 2;
      final g = GraphNode(n, depth, margin + depth * colWidth, y, collapsed);
      nodes.add(g);
      for (final c in placed) {
        edges.add(GraphEdge(g, c, isWireless(n, c.node)));
      }
      return g;
    }

    place(root, 0);
    width = nodes.map((n) => n.x).fold(0.0, max) + margin + 40;
    height = nodes.map((n) => n.y).fold(0.0, max) + margin;
  }

  /// Liaison Wi-Fi : appareil mobile, appareil rangé sous une borne, ou lien supposé.
  static bool isWireless(MapNode parent, MapNode child) =>
      child.guessed ||
      parent.role.startsWith('Borne') ||
      child.role.startsWith('Téléphone') ||
      child.role.startsWith('Tablette');
}

/// Carte du réseau dessinée, déplaçable et zoomable.
class TopologyGraph extends StatefulWidget {
  final MapNode root;
  final bool Function(MapNode) isCollapsed;
  final void Function(MapNode) onTap;
  final void Function(MapNode) onToggle;
  final IconData Function(MapNode) iconFor;

  const TopologyGraph({
    super.key,
    required this.root,
    required this.isCollapsed,
    required this.onTap,
    required this.onToggle,
    required this.iconFor,
  });

  @override
  State<TopologyGraph> createState() => _TopologyGraphState();
}

class _TopologyGraphState extends State<TopologyGraph> {
  final _ctrl = TransformationController();
  Size? _fittedFor;

  @override
  void dispose() {
    _ctrl.dispose();
    super.dispose();
  }

  /// Au premier affichage : tout le dessin en largeur, calé en haut.
  void _fit(Size view, GraphLayout l) {
    if (_fittedFor == view) return;
    _fittedFor = view;
    final s = min(1.0, max(0.6, view.width / l.width)); // lisible d'emblée ; pincer pour tout voir
    _ctrl.value = Matrix4.identity()..scaleByDouble(s, s, 1, 1);
  }

  @override
  Widget build(BuildContext context) {
    final layout = GraphLayout(widget.root, widget.isCollapsed);
    final scheme = Theme.of(context).colorScheme;
    return LayoutBuilder(
      builder: (context, box) {
        _fit(box.biggest, layout);
        return InteractiveViewer(
          transformationController: _ctrl,
          constrained: false,
          minScale: 0.25,
          maxScale: 2.5,
          boundaryMargin: const EdgeInsets.all(200),
          child: SizedBox(
            width: max(layout.width, box.maxWidth),
            height: max(layout.height, box.maxHeight),
            child: Stack(
              children: [
                Positioned.fill(child: CustomPaint(painter: _EdgePainter(layout, scheme))),
                for (final g in layout.nodes)
                  Positioned(
                    left: g.x - 62,
                    top: g.y - 26,
                    width: 124,
                    child: _NodeWidget(
                      g: g,
                      icon: widget.iconFor(g.node),
                      onTap: () => widget.onTap(g.node),
                      onToggle: g.node.children.isEmpty ? null : () => widget.onToggle(g.node),
                    ),
                  ),
              ],
            ),
          ),
        );
      },
    );
  }
}

class _NodeWidget extends StatelessWidget {
  final GraphNode g;
  final IconData icon;
  final VoidCallback onTap;
  final VoidCallback? onToggle;
  const _NodeWidget({required this.g, required this.icon, required this.onTap, this.onToggle});

  @override
  Widget build(BuildContext context) {
    final n = g.node;
    final scheme = Theme.of(context).colorScheme;
    final t = Theme.of(context).textTheme;
    final w = n.worst;
    final group = n.kind == NodeKind.group || n.kind == NodeKind.site;
    final ring = w == Status.ok ? scheme.outlineVariant : w.color;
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
              Container(
                width: 52,
                height: 52,
                decoration: BoxDecoration(
                  color: group ? scheme.surfaceContainerHighest : scheme.surface,
                  shape: BoxShape.circle,
                  border: Border.all(color: ring, width: w == Status.ok ? 1.5 : 2.5),
                  boxShadow: [
                    BoxShadow(color: scheme.shadow.withValues(alpha: 0.12), blurRadius: 6, offset: const Offset(0, 2)),
                  ],
                ),
                child: Icon(icon, size: 26, color: n.muted ? scheme.outline : scheme.primary),
              ),
              if (!group)
                Positioned(
                  right: -1,
                  bottom: -1,
                  child: Container(
                    width: 14,
                    height: 14,
                    decoration: BoxDecoration(
                      color:
                          (n.muted
                                  ? n.status == Status.ok
                                        ? Status.ok
                                        : Status.unknown
                                  : w)
                              .color,
                      shape: BoxShape.circle,
                      border: Border.all(color: scheme.surface, width: 2),
                    ),
                  ),
                ),
              if (g.collapsed)
                Positioned(
                  right: -10,
                  top: -6,
                  child: Container(
                    padding: const EdgeInsets.symmetric(horizontal: 5, vertical: 1),
                    decoration: BoxDecoration(color: scheme.primary, borderRadius: BorderRadius.circular(10)),
                    child: Text('+${n.size}', style: t.labelSmall?.copyWith(color: scheme.onPrimary)),
                  ),
                ),
            ],
          ),
          const SizedBox(height: 4),
          Text(
            n.label,
            maxLines: 2,
            textAlign: TextAlign.center,
            overflow: TextOverflow.ellipsis,
            style: t.labelMedium?.copyWith(fontWeight: group ? FontWeight.w600 : null, height: 1.15),
          ),
          if (n.ip.isNotEmpty)
            Text(n.ip, maxLines: 1, style: t.labelSmall?.copyWith(color: scheme.onSurfaceVariant, fontSize: 10)),
        ],
      ),
    );
  }
}

/// Courbes entre éléments : pleines pour le filaire, pointillés pour le Wi-Fi.
class _EdgePainter extends CustomPainter {
  final GraphLayout l;
  final ColorScheme scheme;
  _EdgePainter(this.l, this.scheme);

  static const wifi = Color(0xFF34A853);

  @override
  void paint(Canvas canvas, Size size) {
    for (final e in l.edges) {
      final down = e.to.node.worst == Status.critical && !e.to.node.muted;
      final color = down ? Status.critical.color.withValues(alpha: 0.7) : (e.wireless ? wifi : scheme.outline);
      final p = Paint()
        ..color = color.withValues(alpha: down || e.wireless ? 0.9 : 0.6)
        ..style = PaintingStyle.stroke
        ..strokeWidth = e.wireless ? 2.2 : 1.8;
      final a = Offset(e.from.x + 28, e.from.y);
      final b = Offset(e.to.x - 28, e.to.y);
      final mx = (a.dx + b.dx) / 2;
      final path = Path()
        ..moveTo(a.dx, a.dy)
        ..cubicTo(mx, a.dy, mx, b.dy, b.dx, b.dy);
      if (e.wireless) {
        for (final m in path.computeMetrics()) {
          for (var d = 0.0; d < m.length; d += 9) {
            canvas.drawPath(m.extractPath(d, min(d + 5, m.length)), p);
          }
        }
      } else {
        canvas.drawPath(path, p);
      }
    }
  }

  @override
  bool shouldRepaint(_EdgePainter o) => o.l != l || o.scheme != scheme;
}
