import 'dart:async';

import 'package:material_ui/material_ui.dart';

import 'api.dart';
import 'models.dart';

/// Données d'un site, partagées par tous les onglets : état (toutes les 30 s)
/// et historique de la dernière heure pour les mini-courbes.
class SiteController extends ChangeNotifier {
  final Site site;
  SiteController(this.site) {
    refresh();
    _timer = Timer.periodic(const Duration(seconds: 30), (_) => refresh());
  }

  SiteStatus? status;
  List<HistorySeries> recent = []; // dernière heure, toutes machines
  Object? error;
  bool loading = true;
  DateTime? fetchedAt;
  Timer? _timer;
  bool _disposed = false;

  VigixApi get api => VigixApi(site);

  List<Machine> get machines => status == null ? [] : Machine.fromStatus(status!);

  List<Result> get problems =>
      (status?.results ?? []).where((r) => r.status != Status.ok && r.check != 'agent').toList()
        ..sort((a, b) => b.status.severity.compareTo(a.status.severity));

  List<Result> get devices =>
      (status?.results ?? []).where((r) => r.check == 'cible').toList()
        ..sort((a, b) => b.status.severity.compareTo(a.status.severity));

  /// Série récente d'une machine (« cpu », « ram »...) ou d'un appareil.
  HistorySeries? recentSeries(String agentKey, String check, String target) {
    for (final s in recent) {
      final agent = s.agent.isEmpty ? '-' : s.agent;
      if (agent == agentKey && s.check == check && s.shortTarget == target) return s;
    }
    return null;
  }

  Future<void> refresh() async {
    try {
      final s = await api.status();
      List<HistorySeries> h = recent;
      try {
        h = await api.history(hours: 1, points: 60);
      } catch (_) {
        // agent plus ancien sans historique : les courbes restent vides
      }
      if (_disposed) return;
      status = s;
      recent = h;
      error = null;
      fetchedAt = DateTime.now();
    } catch (e) {
      if (_disposed) return;
      error = e;
    }
    loading = false;
    notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    _timer?.cancel();
    super.dispose();
  }
}
