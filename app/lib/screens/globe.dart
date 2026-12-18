import 'dart:async';
import 'dart:convert';
import 'dart:math' as math;

import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';
import '../site_controller.dart';
import '../theme/palette.dart';
import '../widgets/common.dart';
import '../topology.dart';
import '../widgets/land_mask.dart';
import 'flows.dart' show flowIn, flowOut, FlowDir;
import '../i18n.dart';

const _newColor = Color(0xFFFFC46B);

/// Carte du monde : avec qui le réseau échange sur Internet, en direct, sur un globe.
class GlobeView extends StatefulWidget {
  final SiteController ctrl;
  final Topology topo;
  const GlobeView({super.key, required this.ctrl, required this.topo});

  @override
  State<GlobeView> createState() => _GlobeViewState();
}

class _GlobeViewState extends State<GlobeView> with SingleTickerProviderStateMixin {
  GeoView? _view;
  Object? _error;
  Timer? _timer;
  FlowDir _dir = FlowDir.both;
  String? _selected;
  final _cam = GlobeCamera();
  late final AnimationController _clock = AnimationController(vsync: this, duration: const Duration(seconds: 600));

  @override
  void initState() {
    super.initState();
    _load();
    _timer = Timer.periodic(const Duration(seconds: 4), (_) => _load());
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _cam.still = MediaQuery.of(context).disableAnimations;
    if (_cam.still) {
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

  /// Appui long : « mon site est ici » (nom facultatif), ou retour à la position automatique.
  Future<void> _placeHome(Offset at, Size size) async {
    final pos = _cam.unproject(at, size);
    if (pos == null) return;
    final (la, lo) = pos;
    final name = TextEditingController(text: _view?.home?.city ?? '');
    final messenger = ScaffoldMessenger.of(context);
    final choice = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(tr('Placer ton site ici ?')),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              '${la.abs().toStringAsFixed(2)}° ${la >= 0 ? 'N' : 'S'}, ${lo.abs().toStringAsFixed(2)}° ${lo >= 0 ? 'E' : 'O'}',
              style: const TextStyle(color: Vx.muted),
            ),
            const SizedBox(height: 12),
            TextField(
              controller: name,
              decoration: InputDecoration(labelText: tr('Nom affiché (facultatif)'), hintText: tr('ex. Rennes')),
            ),
            const SizedBox(height: 8),
            Text(
              tr(
                'Sinon, la position est déduite de ton adresse publique : souvent la ville de ton opérateur, pas la tienne.',
              ),
              style: TextStyle(color: Vx.muted, fontSize: 12),
            ),
          ],
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, 'auto'), child: Text(tr('Position automatique'))),
          TextButton(onPressed: () => Navigator.pop(ctx), child: Text(tr('Annuler'))),
          FilledButton(onPressed: () => Navigator.pop(ctx, 'set'), child: Text(tr('Placer ici'))),
        ],
      ),
    );
    if (choice == null) return;
    try {
      if (choice == 'auto') {
        await widget.ctrl.api.setHome(null);
      } else {
        await widget.ctrl.api.setHome((lat: la, lon: lo, city: name.text.trim()));
        _cam.lookAt(la, lo);
      }
      await _load();
      messenger.showSnackBar(
        SnackBar(
          content: Text(choice == 'auto' ? tr('Position automatique rétablie.') : tr('Ton site est placé ici.')),
        ),
      );
    } on VigixException catch (e) {
      messenger.showSnackBar(SnackBar(content: Text(e.message)));
    }
  }

  Future<void> _load() async {
    try {
      final v = await widget.ctrl.api.geo();
      if (!mounted) return;
      final first = _view == null;
      setState(() {
        _view = v;
        _error = null;
      });
      if (first && v.home != null) _cam.lookAt(v.home!.lat, v.home!.lon, instant: true);
    } catch (e) {
      if (mounted) setState(() => _error = e);
    }
  }

  bool _shown(GeoPoint p) => switch (_dir) {
    FlowDir.both => true,
    FlowDir.inbound => p.inRate >= p.outRate,
    FlowDir.outbound => p.outRate > p.inRate,
  };

  void _pick(GeoPoint p) {
    setState(() => _selected = _selected == p.ip ? null : p.ip);
    if (_selected != null) {
      final h = _view?.home;
      _cam.lookAt(h == null ? p.lat : (p.lat + h.lat) / 2, h == null ? p.lon : _midLon(p.lon, h.lon));
    }
  }

  static double _midLon(double a, double b) {
    var d = b - a;
    if (d > 180) d -= 360;
    if (d < -180) d += 360;
    return a + d / 2;
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final v = _view;
    if (v == null) {
      return Center(
        child: _error != null
            ? Padding(padding: const EdgeInsets.all(24), child: ErrorText(_error!))
            : const CircularProgressIndicator(),
      );
    }
    final points = v.points.where(_shown).toList();
    final sel = v.points.where((p) => p.ip == _selected).firstOrNull;
    final countries = {for (final p in v.points) p.country}.where((c) => c.isNotEmpty).length;
    final fresh = v.points.where((p) => p.isNew).length;

    return ListView(
      padding: const EdgeInsets.fromLTRB(12, 4, 12, 32),
      children: [
        Row(
          spacing: 8,
          children: [
            _Kpi(label: tr('Adresses publiques'), value: '${v.points.length + v.unknown}'),
            _Kpi(label: tr('Pays'), value: '$countries'),
            _Kpi(label: tr('Nouvelles'), value: '$fresh', color: fresh > 0 ? _newColor : null),
          ],
        ),
        const SizedBox(height: 10),
        SegmentedButton<FlowDir>(
          segments: [
            ButtonSegment(value: FlowDir.both, label: Text(tr('Tous'))),
            ButtonSegment(value: FlowDir.inbound, label: Text(tr('Entrants'))),
            ButtonSegment(value: FlowDir.outbound, label: Text(tr('Sortants'))),
          ],
          selected: {_dir},
          showSelectedIcon: false,
          onSelectionChanged: (s) => setState(() => _dir = s.first),
        ),
        const SizedBox(height: 10),
        if (v.state == 'downloading')
          _Banner(
            tr(
              'Première ouverture : le hub télécharge la base de localisation (environ 125 Mo, mise à jour une fois par mois). Les adresses apparaîtront dans quelques minutes.',
            ),
          )
        else if (v.state == 'error')
          _Banner(tr('Base de localisation indisponible : {0}', [v.note]), color: Vx.warning),
        AspectRatio(
          aspectRatio: 1,
          child: Container(
            decoration: BoxDecoration(
              gradient: const RadialGradient(colors: [Color(0xFF191628), Color(0xFF0F0E13)], stops: [0, 0.62]),
              borderRadius: BorderRadius.circular(16),
              border: Border.all(color: Vx.border),
            ),
            clipBehavior: Clip.antiAlias,
            child: Stack(
              children: [
                Positioned.fill(
                  child: LayoutBuilder(
                    builder: (context, box) => GestureDetector(
                      // Un doigt : tourner ; deux doigts : zoomer ; appui long : placer le site.
                      onScaleStart: (_) {
                        _cam.dragging = true;
                        _cam.zoomStart();
                      },
                      onScaleUpdate: (d) => setState(() {
                        if (d.pointerCount > 1) _cam.zoomBy(d.scale);
                        _cam.drag(d.focalPointDelta);
                      }),
                      onScaleEnd: (_) => _cam.dragging = false,
                      onLongPressStart: (d) => _placeHome(d.localPosition, box.biggest),
                      child: Semantics(
                        label: tr('Globe : {0} adresses publiques reliées au site{1}', [
                          points.length,
                          v.home?.city.isNotEmpty == true ? ' (${v.home!.city})' : '',
                        ]),
                        child: CustomPaint(
                          painter: GlobePainter(
                            cam: _cam,
                            clock: _clock,
                            home: v.home,
                            points: points,
                            selected: _selected,
                            dir: _dir,
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
                Positioned(
                  right: 8,
                  top: 8,
                  child: Column(
                    children: [
                      IconButton.filledTonal(
                        tooltip: tr('Zoomer'),
                        onPressed: _cam.zoom >= 4
                            ? null
                            : () => setState(() => _cam.zoom = math.min(4, _cam.zoom * 1.5)),
                        icon: const Icon(Icons.add),
                      ),
                      IconButton.filledTonal(
                        tooltip: tr('Dézoomer'),
                        onPressed: _cam.zoom <= 1
                            ? null
                            : () => setState(() => _cam.zoom = math.max(1, _cam.zoom / 1.5)),
                        icon: const Icon(Icons.remove),
                      ),
                    ],
                  ),
                ),
                if (sel != null)
                  Positioned(
                    left: 10,
                    right: 10,
                    bottom: 10,
                    child: _Card(p: sel, topo: widget.topo),
                  ),
              ],
            ),
          ),
        ),
        const SizedBox(height: 8),
        Wrap(
          spacing: 14,
          runSpacing: 4,
          children: [
            _dot(flowIn, tr('Entrant'), t),
            _dot(flowOut, tr('Sortant'), t),
            _dot(_newColor, tr('Nouvelle adresse'), t, ring: true),
            Text(
              tr('Glisse pour tourner, pince pour zoomer · appui long pour placer ton site'),
              style: t.bodySmall?.copyWith(color: Vx.muted),
            ),
          ],
        ),
        const SizedBox(height: 16),
        Text(tr('Adresses publiques repérées'), style: t.titleMedium?.copyWith(fontWeight: FontWeight.w600)),
        Text(
          tr('Par volume, en direct et sur l\'heure. Touche une adresse pour la voir sur le globe.'),
          style: t.bodySmall?.copyWith(color: Vx.muted),
        ),
        const SizedBox(height: 6),
        if (points.isEmpty)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 16),
            child: Text(
              v.state == 'ready' ? tr('Aucun échange avec Internet mesuré pour l\'instant.') : '…',
              style: t.bodyMedium,
            ),
          ),
        for (final p in points.take(30)) _Row(p: p, selected: p.ip == _selected, onTap: () => _pick(p)),
        if (v.unknown > 0)
          Padding(
            padding: const EdgeInsets.only(top: 8),
            child: Text(
              tr('{0} adresse(s) non situées par la base.', [v.unknown]),
              style: t.bodySmall?.copyWith(color: Vx.muted),
            ),
          ),
        const SizedBox(height: 12),
        Text(
          tr('{0} · position approximative (ville)', [
            v.attribution.isEmpty ? 'IP Geolocation by DB-IP' : v.attribution,
          ]),
          style: t.bodySmall?.copyWith(color: Vx.dim),
        ),
      ],
    );
  }

  Widget _dot(Color c, String label, TextTheme t, {bool ring = false}) => Row(
    mainAxisSize: MainAxisSize.min,
    spacing: 6,
    children: [
      Container(
        width: 9,
        height: 9,
        decoration: BoxDecoration(
          color: ring ? null : c,
          shape: BoxShape.circle,
          border: ring ? Border.all(color: c, width: 1.6) : null,
        ),
      ),
      Text(label, style: t.bodySmall?.copyWith(color: Vx.muted)),
    ],
  );
}

/// Orientation du globe : rotation lente, glisser pour tourner, vol vers une adresse.
class GlobeCamera {
  double lon = 0, lat = 25; // centre de la vue
  double zoom = 1; // 1 : globe entier, jusqu'à 4
  double _zoomStart = 1;
  double? _toLon, _toLat;
  bool dragging = false;
  bool still = false;
  Duration _last = Duration.zero;

  void lookAt(double la, double lo, {bool instant = false}) {
    if (instant || still) {
      lon = lo;
      lat = la.clamp(-60, 70).toDouble();
      _toLon = _toLat = null;
    } else {
      _toLon = lo;
      _toLat = la.clamp(-60, 70).toDouble();
    }
  }

  void drag(Offset d) {
    _toLon = _toLat = null;
    lon -= d.dx * 0.35 / zoom; // zoomé : on tourne moins vite
    lat = (lat + d.dy * 0.35 / zoom).clamp(-60.0, 70.0);
  }

  void zoomStart() => _zoomStart = zoom;
  void zoomBy(double scale) => zoom = (_zoomStart * scale).clamp(1.0, 4.0);

  /// Rayon du globe à l'écran.
  double radius(Size size) => size.shortestSide * 0.38 * zoom;

  /// Point de l'écran → (latitude, longitude), null hors du globe.
  (double, double)? unproject(Offset s, Size size) {
    final rad = radius(size), c = size.center(Offset.zero);
    final x = (s.dx - c.dx) / rad, y2 = -(s.dy - c.dy) / rad;
    final d = x * x + y2 * y2;
    if (d > 1) return null;
    final z2 = math.sqrt(1 - d);
    final l = -lon * math.pi / 180, p = lat * math.pi / 180;
    final v1 = y2 * math.cos(p) + z2 * math.sin(p);
    final z = -y2 * math.sin(p) + z2 * math.cos(p);
    final v0 = x * math.cos(l) - z * math.sin(l);
    final v2 = x * math.sin(l) + z * math.cos(l);
    return (math.asin(v1.clamp(-1.0, 1.0)) * 180 / math.pi, math.atan2(v0, v2) * 180 / math.pi);
  }

  /// Avance la caméra jusqu'à l'instant t.
  void tick(Duration t) {
    final dt = _last == Duration.zero ? 0.0 : (t - _last).inMicroseconds / 1e6;
    _last = t;
    if (dt <= 0 || dt > 0.5) return;
    final tl = _toLon, ta = _toLat;
    if (tl != null && ta != null) {
      var d = ((tl - lon + 540) % 360) - 180;
      final k = math.min(1.0, dt * 4);
      lon += d * k;
      lat += (ta - lat) * k;
      d = ((tl - lon + 540) % 360) - 180;
      if (d.abs() < 0.2 && (ta - lat).abs() < 0.2) _toLon = _toLat = null;
    } else if (!dragging && !still) {
      lon += dt * 2.5; // un tour en 2 min 30
    }
  }
}

List<List<double>>? _landCache;

/// Points des terres émergées (vecteurs unitaires), plus clairsemés près des pôles.
List<List<double>> landPoints() {
  if (_landCache != null) return _landCache!;
  final bits = base64.decode(landMask);
  final out = <List<double>>[];
  for (var r = 0; r < 90; r++) {
    final lat = 89.0 - r * 2;
    final skip = math.max(1, (1 / math.max(0.15, math.cos(lat * math.pi / 180))).round());
    for (var c = 0; c < 180; c += skip) {
      final i = r * 180 + c;
      if ((bits[i >> 3] >> (7 - (i & 7))) & 1 == 1) out.add(vec(lat, -179.0 + c * 2));
    }
  }
  return _landCache = out;
}

List<double> vec(double lat, double lon) {
  final p = lat * math.pi / 180, l = lon * math.pi / 180;
  return [math.cos(p) * math.sin(l), math.sin(p), math.cos(p) * math.cos(l)];
}

class GlobePainter extends CustomPainter {
  final GlobeCamera cam;
  final AnimationController clock;
  final GeoPoint? home;
  final List<GeoPoint> points;
  final String? selected;
  final FlowDir dir;

  GlobePainter({
    required this.cam,
    required this.clock,
    required this.home,
    required this.points,
    required this.selected,
    required this.dir,
  }) : super(repaint: clock);

  // Projection orthographique : (x, y à l'écran, z > 0 face visible, r distance au centre).
  ({double x, double y, double z, double r}) _proj(List<double> v, double rad, Offset c) {
    final l = -cam.lon * math.pi / 180, p = cam.lat * math.pi / 180;
    final x = v[0] * math.cos(l) + v[2] * math.sin(l);
    final z = -v[0] * math.sin(l) + v[2] * math.cos(l);
    final y2 = v[1] * math.cos(p) - z * math.sin(p);
    final z2 = v[1] * math.sin(p) + z * math.cos(p);
    return (x: c.dx + x * rad, y: c.dy - y2 * rad, z: z2, r: math.sqrt(x * x + y2 * y2));
  }

  /// Arc de grand cercle, soulevé au milieu.
  static List<double> _arc(List<double> a, List<double> b, double t) {
    final dot = (a[0] * b[0] + a[1] * b[1] + a[2] * b[2]).clamp(-1.0, 1.0);
    final w = math.acos(dot);
    final s = math.sin(w);
    final k1 = s < 1e-6 ? 1 - t : math.sin((1 - t) * w) / s;
    final k2 = s < 1e-6 ? t : math.sin(t * w) / s;
    final h = 1 + math.sin(math.pi * t) * (0.04 + w * 0.13);
    return [(a[0] * k1 + b[0] * k2) * h, (a[1] * k1 + b[1] * k2) * h, (a[2] * k1 + b[2] * k2) * h];
  }

  @override
  void paint(Canvas canvas, Size size) {
    cam.tick(clock.lastElapsedDuration ?? Duration.zero);
    final t = (clock.lastElapsedDuration?.inMicroseconds ?? 0) / 1e6;
    final c = size.center(Offset.zero);
    final rad = cam.radius(size);

    // Halo et océan.
    canvas.drawCircle(
      c,
      rad * 1.22,
      Paint()
        ..shader = RadialGradient(
          colors: [Vx.accent.withValues(alpha: 0.2), Vx.accent.withValues(alpha: 0)],
          stops: const [0.74, 1],
        ).createShader(Rect.fromCircle(center: c, radius: rad * 1.22)),
    );
    canvas.drawCircle(
      c,
      rad,
      Paint()
        ..shader = const RadialGradient(
          center: Alignment(-0.35, -0.4),
          colors: [Color(0xFF1F1B33), Color(0xFF121019)],
        ).createShader(Rect.fromCircle(center: c, radius: rad)),
    );
    canvas.drawCircle(
      c,
      rad,
      Paint()
        ..style = PaintingStyle.stroke
        ..color = Vx.accent.withValues(alpha: 0.35),
    );

    // Terres, en points.
    final land = Paint();
    final dotSize = math.max(1.2, rad / 140);
    for (final v in landPoints()) {
      final q = _proj(v, rad, c);
      if (q.z <= 0) continue;
      land.color = Color.fromRGBO(150, 138, 230, 0.18 + q.z * 0.5);
      canvas.drawRect(Rect.fromCenter(center: Offset(q.x, q.y), width: dotSize, height: dotSize), land);
    }

    final h = home;
    final hv = h == null ? null : vec(h.lat, h.lon);
    bool vis(({double x, double y, double z, double r}) p) => p.z > 0 || p.r > rad;

    for (final p in points) {
      final b = vec(p.lat, p.lon);
      final sel = p.ip == selected;
      if (hv != null) {
        // Arc maison ↔ adresse.
        const n = 40;
        final line = Paint()
          ..style = PaintingStyle.stroke
          ..strokeWidth = sel ? 2 : 1.1
          ..color = sel ? const Color(0xCCC8BEFF) : Vx.accent.withValues(alpha: 0.38);
        ({double x, double y, double z, double r})? prev;
        for (var s = 0; s <= n; s++) {
          final q = _proj(_arc(hv, b, s / n), rad, c);
          if (prev != null && vis(q) && vis(prev)) canvas.drawLine(Offset(prev.x, prev.y), Offset(q.x, q.y), line);
          prev = q;
        }
        // Points qui circulent : entrant vers la maison, sortant vers l'adresse.
        void dots(double rate, bool inbound, Color color, Color glow) {
          final mbps = rate * 8 / 1e6;
          if (mbps < 0.01 || cam.still) return;
          final count = math.max(1, math.min(8, (math.sqrt(mbps) * 1.4).round()));
          final g = Paint()
            ..color = glow.withValues(alpha: 0.6)
            ..maskFilter = const MaskFilter.blur(BlurStyle.normal, 4);
          final d = Paint()..color = color;
          for (var k = 0; k < count; k++) {
            final u = (t * 0.28 + k / count) % 1.0;
            final q = _proj(_arc(hv, b, inbound ? 1 - u : u), rad, c);
            if (!vis(q)) continue;
            canvas.drawCircle(Offset(q.x, q.y), sel ? 4.5 : 3.8, g);
            canvas.drawCircle(Offset(q.x, q.y), sel ? 2.4 : 2, d);
          }
        }

        if (dir != FlowDir.outbound) dots(p.inRate, true, flowIn, flowIn);
        if (dir != FlowDir.inbound) dots(p.outRate, false, flowOut, const Color(0xFFFF9646));
      }
      // Repère de l'adresse : taille selon le volume, anneau si nouvelle.
      final q = _proj(b, rad, c);
      if (q.z <= 0) continue;
      final size = 2.5 + math.sqrt((p.live + p.hour / 3600) * 8 / 1e6) * 1.1;
      final color = p.isNew ? _newColor : const Color(0xFFB3A9FF);
      if (!cam.still) {
        final pulse = (t * 0.8 + p.lat.abs() / 90) % 1.0;
        canvas.drawCircle(
          Offset(q.x, q.y),
          size + pulse * 10,
          Paint()
            ..style = PaintingStyle.stroke
            ..strokeWidth = 1.2
            ..color = color.withValues(alpha: (1 - pulse) * 0.6),
        );
      }
      canvas.drawCircle(Offset(q.x, q.y), math.min(size, 9), Paint()..color = color);
      if (sel) _label(canvas, '${p.label} · ${p.city}', Offset(q.x + size + 6, q.y - 7));
    }

    if (hv != null) {
      final q = _proj(hv, rad, c);
      if (q.z > 0) {
        final o = Offset(q.x, q.y);
        canvas.drawCircle(o, 11, Paint()..color = Vx.accent.withValues(alpha: 0.25));
        canvas.drawCircle(o, 5.5, Paint()..color = Vx.accent);
        canvas.drawCircle(
          o,
          5.5,
          Paint()
            ..style = PaintingStyle.stroke
            ..strokeWidth = 2
            ..color = const Color(0xFF0F0E13),
        );
        _label(canvas, h!.city.isEmpty ? tr('Ton site') : tr('Ton site · {0}', [h.city]), Offset(q.x + 12, q.y - 18));
      }
    }
  }

  void _label(Canvas canvas, String text, Offset at) {
    final tp = TextPainter(
      text: TextSpan(
        text: text,
        style: const TextStyle(color: Color(0xFFEEEDF2), fontSize: 11.5, fontWeight: FontWeight.w600),
      ),
      textDirection: TextDirection.ltr,
    )..layout(maxWidth: 220);
    tp.paint(canvas, at);
  }

  @override
  bool shouldRepaint(GlobePainter old) =>
      old.points != points || old.selected != selected || old.dir != dir || old.home != home;
}

class _Kpi extends StatelessWidget {
  final String label, value;
  final Color? color;
  const _Kpi({required this.label, required this.value, this.color});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    return Expanded(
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
            Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: t.labelSmall?.copyWith(color: Vx.muted),
            ),
            Text(
              value,
              style: t.titleMedium?.copyWith(fontWeight: FontWeight.w700, color: color),
            ),
          ],
        ),
      ),
    );
  }
}

class _Banner extends StatelessWidget {
  final String text;
  final Color color;
  const _Banner(this.text, {this.color = Vx.accent});

  @override
  Widget build(BuildContext context) => Container(
    margin: const EdgeInsets.only(bottom: 10),
    padding: const EdgeInsets.all(12),
    decoration: BoxDecoration(
      color: Vx.accentBg,
      borderRadius: BorderRadius.circular(12),
      border: Border.all(color: color.withValues(alpha: 0.5)),
    ),
    child: Text(text, style: Theme.of(context).textTheme.bodySmall),
  );
}

class _Card extends StatelessWidget {
  final GeoPoint p;
  final Topology topo;
  const _Card({required this.p, required this.topo});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final who = topo.ipName[p.local] ?? p.local;
    return Container(
      padding: const EdgeInsets.fromLTRB(14, 10, 14, 10),
      decoration: BoxDecoration(
        color: const Color(0xF017161D),
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: p.isNew ? _newColor.withValues(alpha: 0.6) : Vx.accentLine),
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(p.label, style: t.titleSmall?.copyWith(fontWeight: FontWeight.w700)),
              ),
              if (p.isNew) Text(tr('Nouvelle'), style: t.labelSmall?.copyWith(color: _newColor)),
            ],
          ),
          Text(
            [p.place, p.ip, if (p.asn > 0) 'AS${p.asn}'].where((s) => s.isNotEmpty).join(' · '),
            style: t.bodySmall?.copyWith(color: Vx.muted),
          ),
          if (who.isNotEmpty) Text(tr('Échange surtout avec {0}', [who]), style: t.bodySmall),
          Text(
            '↓ ${formatRate(p.inRate)}   ↑ ${formatRate(p.outRate)}',
            style: t.labelMedium?.copyWith(color: Vx.text),
          ),
        ],
      ),
    );
  }
}

class _Row extends StatelessWidget {
  final GeoPoint p;
  final bool selected;
  final VoidCallback onTap;
  const _Row({required this.p, required this.selected, required this.onTap});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final dominantIn = p.inRate >= p.outRate;
    return Material(
      color: selected ? Vx.accentBg : Colors.transparent,
      borderRadius: BorderRadius.circular(10),
      child: InkWell(
        borderRadius: BorderRadius.circular(10),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 9),
          child: Row(
            children: [
              Container(
                width: 9,
                height: 9,
                decoration: BoxDecoration(color: p.isNew ? _newColor : const Color(0xFFB3A9FF), shape: BoxShape.circle),
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text.rich(
                      TextSpan(
                        children: [
                          TextSpan(
                            text: p.label,
                            style: const TextStyle(fontWeight: FontWeight.w600),
                          ),
                          if (p.city.isNotEmpty)
                            TextSpan(
                              text: ' · ${p.city}',
                              style: TextStyle(color: Vx.muted),
                            ),
                        ],
                      ),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: t.bodyMedium,
                    ),
                    Text(p.ip, style: t.bodySmall?.copyWith(color: Vx.muted)),
                  ],
                ),
              ),
              Column(
                crossAxisAlignment: CrossAxisAlignment.end,
                children: [
                  Text(
                    dominantIn ? '↓ ${formatRate(p.inRate)}' : '↑ ${formatRate(p.outRate)}',
                    style: t.labelMedium?.copyWith(color: dominantIn ? flowIn : flowOut),
                  ),
                  if (p.isNew) Text(tr('Nouvelle'), style: t.labelSmall?.copyWith(color: _newColor)),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}
