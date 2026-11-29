import 'package:material_ui/material_ui.dart';

import '../theme/palette.dart';

/// Logo Vigix « la vigie » : deux liens qui convergent vers un point qui veille,
/// avec les ondes d'un radar. Dessiné en vectoriel, net à toutes les tailles.
class VigixMark extends StatelessWidget {
  final double size;
  final Color color;
  final Color nodes;
  const VigixMark({super.key, this.size = 48, this.color = Vx.accent, this.nodes = Vx.text});

  @override
  Widget build(BuildContext context) => CustomPaint(size: Size.square(size), painter: _MarkPainter(color, nodes));
}

/// Icône complète : le logo sur sa tuile arrondie, comme l'icône de l'appli.
class VigixIcon extends StatelessWidget {
  final double size;
  const VigixIcon({super.key, this.size = 72});

  @override
  Widget build(BuildContext context) => Container(
    width: size,
    height: size,
    decoration: BoxDecoration(
      borderRadius: BorderRadius.circular(size * 0.24),
      border: Border.all(color: Vx.border),
      gradient: const RadialGradient(
        center: Alignment(0, -0.2),
        radius: 0.9,
        colors: [Color(0xFF2A2450), Vx.panel, Vx.sunken],
        stops: [0, 0.7, 1],
      ),
      boxShadow: [BoxShadow(color: Vx.accent.withValues(alpha: 0.25), blurRadius: size * 0.4)],
    ),
    alignment: Alignment.center,
    child: VigixMark(size: size * 0.62),
  );
}

class _MarkPainter extends CustomPainter {
  final Color color, nodes;
  _MarkPainter(this.color, this.nodes);

  @override
  void paint(Canvas canvas, Size size) {
    final k = size.width / 100;
    canvas
      ..save()
      ..scale(k)
      ..translate(0, -4);
    Paint stroke(double w, double a) => Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = w
      ..strokeCap = StrokeCap.round
      ..strokeJoin = StrokeJoin.round
      ..color = color.withValues(alpha: a);
    canvas
      ..drawPath(
        Path()
          ..moveTo(36, 84)
          ..quadraticBezierTo(50, 93, 64, 84),
        stroke(4, 0.45),
      )
      ..drawPath(
        Path()
          ..moveTo(28, 90)
          ..quadraticBezierTo(50, 104, 72, 90),
        stroke(4, 0.22),
      )
      ..drawPath(
        Path()
          ..moveTo(22, 22)
          ..lineTo(50, 70)
          ..lineTo(78, 22),
        stroke(9, 1),
      )
      ..drawCircle(const Offset(22, 22), 8, Paint()..color = nodes)
      ..drawCircle(const Offset(78, 22), 8, Paint()..color = nodes)
      ..drawCircle(const Offset(50, 70), 10, Paint()..color = color)
      ..restore();
  }

  @override
  bool shouldRepaint(_MarkPainter o) => o.color != color || o.nodes != nodes;
}
