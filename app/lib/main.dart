import 'package:material_ui/material_ui.dart';

import 'package:flutter_foreground_task/flutter_foreground_task.dart';

import 'push/service.dart';
import 'screens/home.dart';
import 'store.dart';
import 'theme/palette.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  PushService.init();
  final store = SiteStore();
  store.load().then((_) => PushService.resume(store.sites.where((s) => s.hasPush && !s.demo).length));
  runApp(WithForegroundTask(child: VigixApp(store: store)));
}

/// Couleur de la marque : le bleu-violet de la palette Vigix.
const brand = Vx.accent;

class VigixApp extends StatelessWidget {
  final SiteStore store;
  const VigixApp({super.key, required this.store});

  ThemeData buildTheme() => _theme();

  ThemeData _theme() {
    final scheme = Vx.scheme;
    final border = RoundedRectangleBorder(
      borderRadius: BorderRadius.circular(16),
      side: const BorderSide(color: Vx.border),
    );
    return ThemeData(
      colorScheme: scheme,
      useMaterial3: true,
      scaffoldBackgroundColor: Vx.ground,
      cardTheme: CardThemeData(elevation: 0, color: Vx.panel, shape: border, margin: EdgeInsets.zero),
      appBarTheme: const AppBarTheme(backgroundColor: Vx.ground, scrolledUnderElevation: 0, centerTitle: false),
      navigationBarTheme: NavigationBarThemeData(
        backgroundColor: Vx.sunken,
        indicatorColor: Vx.accentBg,
        surfaceTintColor: Colors.transparent,
        iconTheme: WidgetStateProperty.resolveWith(
          (s) => IconThemeData(color: s.contains(WidgetState.selected) ? Vx.accent : Vx.muted),
        ),
        labelTextStyle: WidgetStateProperty.resolveWith(
          (s) => TextStyle(
            fontSize: 12,
            color: s.contains(WidgetState.selected) ? Vx.accent : Vx.muted,
            fontWeight: s.contains(WidgetState.selected) ? FontWeight.w600 : FontWeight.w400,
          ),
        ),
      ),
      bottomSheetTheme: const BottomSheetThemeData(backgroundColor: Vx.panel, surfaceTintColor: Colors.transparent),
      dividerTheme: const DividerThemeData(color: Vx.border),
      chipTheme: const ChipThemeData(
        backgroundColor: Vx.panel,
        side: BorderSide(color: Vx.border),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Vigix',
      debugShowCheckedModeBanner: false,
      theme: _theme(),
      darkTheme: _theme(),
      themeMode: ThemeMode.dark,
      home: HomeScreen(store: store),
    );
  }
}
