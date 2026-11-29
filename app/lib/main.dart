import 'package:material_ui/material_ui.dart';

import 'package:flutter_foreground_task/flutter_foreground_task.dart';

import 'push/service.dart';
import 'screens/home.dart';
import 'store.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  PushService.init();
  final store = SiteStore();
  store.load().then((_) => PushService.resume(store.sites.where((s) => s.hasPush && !s.demo).length));
  runApp(WithForegroundTask(child: VigixApp(store: store)));
}

/// Couleur de la marque : un bleu nuit, celui de la vigie qui veille.
const brand = Color(0xFF1F4E8C);

class VigixApp extends StatelessWidget {
  final SiteStore store;
  const VigixApp({super.key, required this.store});

  ThemeData _theme(Brightness b) {
    final scheme = ColorScheme.fromSeed(seedColor: brand, brightness: b);
    return ThemeData(
      colorScheme: scheme,
      useMaterial3: true,
      cardTheme: CardThemeData(
        elevation: 0,
        color: scheme.surfaceContainerLow,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
        margin: EdgeInsets.zero,
      ),
      appBarTheme: AppBarTheme(backgroundColor: scheme.surface, scrolledUnderElevation: 0, centerTitle: false),
    );
  }

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Vigix',
      debugShowCheckedModeBanner: false,
      theme: _theme(Brightness.light),
      darkTheme: _theme(Brightness.dark),
      home: HomeScreen(store: store),
    );
  }
}
