import 'dart:async';

import 'package:material_ui/material_ui.dart';

import 'api.dart';
import 'models.dart';
import 'store.dart';

/// Données d'un site, partagées par tous les onglets : état (toutes les 30 s)
/// et historique de la dernière heure pour les mini-courbes.
class SiteController extends ChangeNotifier {
  Site site; // mis à jour quand la pile du site change (adresses de secours)
  final SiteStore? store; // préférences d'affichage (épinglés, sections) ; absent dans les tests
  SiteController(this.site, [this.store]) {
    store?.addListener(_onStore);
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

  /// Problèmes qui alertent : les éléments « sans alerte » n'y figurent pas.
  List<Result> get problems =>
      (status?.results ?? []).where((r) => r.status != Status.ok && r.check != 'agent' && !r.muted).toList()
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

  // --- Personnalisation -----------------------------------------------------

  List<String> get pinKeys => store?.pins(site) ?? const [];
  bool isPinned(Result r) => pinKeys.contains(r.key);
  Future<void> togglePin(Result r) async => store?.togglePin(site, r.key);
  bool sectionVisible(String section) => !(store?.hidden(site).contains(section) ?? false);
  Future<void> toggleSection(String section) async => store?.toggleSection(site, section);

  /// Éléments épinglés présents dans la dernière collecte, dans l'ordre d'épinglage.
  List<Result> get pinned {
    final byKey = {for (final r in status?.results ?? <Result>[]) r.key: r};
    return [for (final k in pinKeys) ?byKey[k]];
  }

  /// Coupe ou rétablit les alertes d'un élément, puis met l'affichage à jour.
  Future<void> setAlert(Result r, bool alert) async {
    await api.setAlert(r, alert);
    final list = status?.results;
    if (list != null) {
      final i = list.indexWhere((x) => x.key == r.key);
      if (i >= 0) list[i] = list[i].withMuted(!alert);
    }
    notifyListeners();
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
      _learnStack();
      _relocate();
      if (store != null && !site.demo && s.publicIp.isNotEmpty) store!.learnPublicIp(site, s.publicIp);
      error = null;
      fetchedAt = DateTime.now();
    } catch (e) {
      if (_disposed) return;
      error = e;
    }
    loading = false;
    notifyListeners();
  }

  DateTime? _stackAt;

  /// Toutes les 5 minutes : adresses et certificats des agents de secours.
  void _learnStack() {
    if (store == null || site.demo) return;
    if (_stackAt != null && DateTime.now().difference(_stackAt!) < const Duration(minutes: 5)) return;
    _stackAt = DateTime.now();
    api.stack().then((info) {
      if (info != null && !_disposed) store!.learnStack(site, info);
    }, onError: (_) {});
  }

  DateTime? _relocateAt;

  /// L'adresse principale ne répond plus mais le hub, si (accès distant ou adresse
  /// de secours) : il annonce ses adresses actuelles ; si l'enregistrée n'y est plus
  /// (réseau refait), on essaie les nouvelles et on garde celle où il répond.
  void _relocate() {
    if (store == null || site.demo) return;
    final via = VigixApi.activeUrl(site);
    if (via == null || via == site.url) return;
    if (_relocateAt != null && DateTime.now().difference(_relocateAt!) < const Duration(minutes: 15)) return;
    _relocateAt = DateTime.now();
    final s = site;
    api.addresses().then((announced) async {
      final candidates = relocationCandidates(s.url, announced);
      if (candidates == null) return;
      final ok = await Future.wait(candidates.map(VigixApi(s).answersAt));
      final i = ok.indexOf(true);
      if (i < 0 || _disposed) return;
      VigixApi.useDirect(s, candidates[i]);
      await store!.relocate(s, candidates[i]);
    }, onError: (_) {});
  }

  void _onStore() {
    final fresh = store?.sites.where((s) => s.id == site.id).firstOrNull;
    if (fresh != null) site = fresh;
    notifyListeners();
  }

  @override
  void dispose() {
    store?.removeListener(_onStore);
    _disposed = true;
    _timer?.cancel();
    super.dispose();
  }
}
