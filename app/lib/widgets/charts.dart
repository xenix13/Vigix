import 'dart:math' as math;

import 'package:material_ui/material_ui.dart';

import '../models.dart';
import '../i18n.dart';

/// Couleur d'une valeur selon les seuils de Vigix (pourcentages).
Color levelColor(BuildContext context, double? v, String unit) {
  if (v == null || unit != '%') return Theme.of(context).colorScheme.primary;
  if (v >= 95) return Status.critical.color;
  if (v >= 85) return Status.warning.color;
  return Theme.of(context).colorScheme.primary;
}

String formatValue(double v, String unit) {
  final n = v >= 100 || v == v.roundToDouble() ? v.toStringAsFixed(0) : decimal(v, 1);
  return switch (unit) {
    '%' => '$n %',
    'ms' => '$n ms',
    '°C' => '$n °C',
    'Mo' => tr('{0} Mo', [n]),
    _ => n,
  };
}

/// Mini-courbe sans axe, pour les listes et les cartes.
class Sparkline extends StatelessWidget {
  final List<HistoryPoint> points;
  final Color color;
  final double? max;
  const Sparkline({super.key, required this.points, required this.color, this.max});

  @override
  Widget build(BuildContext context) => CustomPaint(
    painter: _LinePainter(points: points, color: color, fixedMax: max, axes: false, grid: null, label: null),
  );
}

/// Graphique complet : titre, dernière valeur, grille, axes horaires.
class ChartCard extends StatelessWidget {
  final HistorySeries series;
  final String title;
  const ChartCard({super.key, required this.series, required this.title});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final last = series.last;
    final color = levelColor(context, last, series.unit);
    final values = series.points.map((p) => p.v);
    final hasData = series.points.length >= 2;
    return Card(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 14, 16, 12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                Expanded(child: Text(title, style: theme.textTheme.titleSmall)),
                if (last != null)
                  Text(
                    formatValue(last, series.unit),
                    style: theme.textTheme.titleLarge?.copyWith(color: color, fontWeight: FontWeight.w700),
                  ),
              ],
            ),
            if (hasData)
              Text(
                tr('min {0} · moy. {1} · max {2}', [
                  formatValue(values.reduce(math.min), series.unit),
                  formatValue(values.reduce((a, b) => a + b) / series.points.length, series.unit),
                  formatValue(values.reduce(math.max), series.unit),
                ]),
                style: theme.textTheme.bodySmall,
              ),
            const SizedBox(height: 12),
            SizedBox(
              height: 140,
              child: hasData
                  ? CustomPaint(
                      size: Size.infinite,
                      painter: _LinePainter(
                        points: series.points,
                        color: color,
                        fixedMax: series.unit == '%' ? 100 : null,
                        axes: true,
                        grid: theme.colorScheme.outlineVariant,
                        label: theme.textTheme.labelSmall?.copyWith(color: theme.colorScheme.onSurfaceVariant),
                        unit: series.unit,
                      ),
                    )
                  : Center(
                      child: Text(
                        tr('L\'historique se remplit au fil des minutes.'),
                        style: theme.textTheme.bodySmall,
                        textAlign: TextAlign.center,
                      ),
                    ),
            ),
          ],
        ),
      ),
    );
  }
}

class _LinePainter extends CustomPainter {
  final List<HistoryPoint> points;
  final Color color;
  final double? fixedMax;
  final bool axes;
  final Color? grid;
  final TextStyle? label;
  final String unit;

  _LinePainter({
    required this.points,
    required this.color,
    required this.fixedMax,
    required this.axes,
    required this.grid,
    required this.label,
    this.unit = '',
  });

  @override
  void paint(Canvas canvas, Size size) {
    if (points.length < 2) return;
    final left = axes ? 40.0 : 0.0, bottom = axes ? 18.0 : 0.0;
    final w = size.width - left, h = size.height - bottom;

    var lo = fixedMax != null ? 0.0 : points.map((p) => p.v).reduce(math.min);
    var hi = fixedMax ?? points.map((p) => p.v).reduce(math.max);
    if (fixedMax == null) {
      final pad = math.max((hi - lo) * 0.15, 1.0);
      lo = math.max(0, lo - pad);
      hi = hi + pad;
    }
    if (hi <= lo) hi = lo + 1;
    final t0 = points.first.t.millisecondsSinceEpoch.toDouble();
    final t1 = math.max(points.last.t.millisecondsSinceEpoch.toDouble(), t0 + 1);
    Offset at(HistoryPoint p) =>
        Offset(left + (p.t.millisecondsSinceEpoch - t0) / (t1 - t0) * w, h - (p.v - lo) / (hi - lo) * h);

    if (axes && grid != null) {
      final gp = Paint()
        ..color = grid!
        ..strokeWidth = 1;
      for (var i = 0; i <= 2; i++) {
        final y = h * i / 2;
        canvas.drawLine(Offset(left, y), Offset(size.width, y), gp);
        _text(canvas, formatValue(hi - (hi - lo) * i / 2, unit), Offset(0, y - 7), left - 6, TextAlign.right);
      }
      _text(canvas, _hm(points.first.t), Offset(left, h + 4), 60, TextAlign.left);
      _text(canvas, _hm(points.last.t), Offset(size.width - 60, h + 4), 60, TextAlign.right);
    }

    final line = Path()..moveTo(at(points.first).dx, at(points.first).dy);
    for (final p in points.skip(1)) {
      final o = at(p);
      line.lineTo(o.dx, o.dy);
    }
    final fill = Path.from(line)
      ..lineTo(at(points.last).dx, h)
      ..lineTo(at(points.first).dx, h)
      ..close();
    canvas.drawPath(
      fill,
      Paint()
        ..shader = LinearGradient(
          begin: Alignment.topCenter,
          end: Alignment.bottomCenter,
          colors: [color.withValues(alpha: 0.28), color.withValues(alpha: 0.0)],
        ).createShader(Rect.fromLTWH(0, 0, size.width, h)),
    );
    canvas.drawPath(
      line,
      Paint()
        ..color = color
        ..style = PaintingStyle.stroke
        ..strokeWidth = axes ? 2 : 1.6
        ..strokeJoin = StrokeJoin.round,
    );
    if (axes) canvas.drawCircle(at(points.last), 3.5, Paint()..color = color);
  }

  void _text(Canvas c, String s, Offset o, double width, TextAlign align) {
    final tp = TextPainter(
      text: TextSpan(text: s, style: label),
      textAlign: align,
      textDirection: TextDirection.ltr,
    )..layout(minWidth: width, maxWidth: width);
    tp.paint(c, o);
  }

  static String _hm(DateTime d) => '${d.hour.toString().padLeft(2, '0')}:${d.minute.toString().padLeft(2, '0')}';

  @override
  bool shouldRepaint(covariant _LinePainter old) => old.points != points || old.color != color;
}

/// Petite jauge horizontale (CPU, RAM) pour les cartes de machines.
class MiniGauge extends StatelessWidget {
  final String label;
  final double? value;
  final List<HistoryPoint> history;
  const MiniGauge({super.key, required this.label, required this.value, this.history = const []});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final color = levelColor(context, value, '%');
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            Text(label, style: theme.textTheme.labelMedium),
            const Spacer(),
            Text(
              value == null ? '–' : formatValue(value!, '%'),
              style: theme.textTheme.labelLarge?.copyWith(color: color, fontWeight: FontWeight.w700),
            ),
          ],
        ),
        const SizedBox(height: 6),
        SizedBox(
          height: 26,
          width: double.infinity,
          child: history.length >= 2
              ? Sparkline(points: history, color: color, max: 100)
              : Align(
                  alignment: Alignment.bottomCenter,
                  child: ClipRRect(
                    borderRadius: BorderRadius.circular(4),
                    child: LinearProgressIndicator(
                      value: (value ?? 0) / 100,
                      minHeight: 6,
                      color: color,
                      backgroundColor: theme.colorScheme.surfaceContainerHighest,
                    ),
                  ),
                ),
        ),
      ],
    );
  }
}
