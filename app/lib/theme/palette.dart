import 'package:material_ui/material_ui.dart';

/// Palette Vigix : graphite chaud et bleu-violet (pervenche).
/// Les couleurs d'état restent universelles : vert, ambre, rouge.
abstract final class Vx {
  static const ground = Color(0xFF0F0E13);
  static const sunken = Color(0xFF131219);
  static const panel = Color(0xFF17161D);
  static const raised = Color(0xFF1E1D26);
  static const track = Color(0xFF25232E);
  static const border = Color(0xFF2A2833);
  static const text = Color(0xFFEEEDF2);
  static const muted = Color(0xFF9A97A8);
  static const dim = Color(0xFF6E6B7B);

  static const accent = Color(0xFF8B7CFF);
  static const accentSoft = Color(0xFFB3A9FF);
  static const accentGlow = Color(0xFFE2DDFF);
  static const accentBg = Color(0xFF221E3D);
  static const accentLine = Color(0xFF3B3470);
  static const onAccent = Color(0xFF120F26);

  static const wifi = Color(0xFFFF8FB1); // liaisons sans fil
  static const remote = Color(0xFFA3E635); // accès distant

  static const ok = Color(0xFF4ADE80);
  static const warning = Color(0xFFF5B841);
  static const critical = Color(0xFFF26D6D);
  static const unknown = dim;

  static ColorScheme get scheme => const ColorScheme(
    brightness: Brightness.dark,
    primary: accent,
    onPrimary: onAccent,
    primaryContainer: accentBg,
    onPrimaryContainer: Color(0xFFCFC8FF),
    secondary: accentSoft,
    onSecondary: onAccent,
    secondaryContainer: accentBg,
    onSecondaryContainer: Color(0xFFCFC8FF),
    tertiary: remote,
    onTertiary: Color(0xFF13200A),
    error: critical,
    onError: Color(0xFF2A0B0D),
    errorContainer: Color(0xFF3A1518),
    onErrorContainer: Color(0xFFFFC9C9),
    surface: ground,
    onSurface: text,
    onSurfaceVariant: muted,
    surfaceContainerLowest: Color(0xFF0C0B10),
    surfaceContainerLow: sunken,
    surfaceContainer: panel,
    surfaceContainerHigh: raised,
    surfaceContainerHighest: track,
    outline: dim,
    outlineVariant: border,
    shadow: Colors.black,
    inverseSurface: text,
    onInverseSurface: ground,
    inversePrimary: Color(0xFF5B4BD6),
  );
}
