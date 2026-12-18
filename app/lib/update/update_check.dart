import '../api.dart';
import '../store.dart';
import 'releases.dart';
import '../i18n.dart';

/// Nouvelle version disponible pour l'appli et/ou les agents du site.
class UpdateNotice {
  final ReleaseInfo release;
  final bool app; // l'appli de ce téléphone est à mettre à jour
  final int agents; // agents du site en retard
  const UpdateNotice(this.release, {required this.app, required this.agents});

  String get message {
    final parts = [if (app) tr('l\'appli'), if (agents > 0) agents == 1 ? '1 agent' : '$agents agents'];
    return tr('Vigix {0} est disponible ({1}).', [release.version, parts.join(tr(' et '))]);
  }
}

/// Vérifie au plus deux fois par jour s'il existe une nouvelle version, sauf
/// pour une version que l'utilisateur a choisi d'ignorer (« Plus tard »).
Future<UpdateNotice?> checkForUpdates(SiteStore store, VigixApi api, {bool force = false}) async {
  final last = DateTime.tryParse(store.globalPref('update.checked') ?? '');
  if (!force && last != null && DateTime.now().difference(last) < const Duration(hours: 12)) return null;
  await store.setGlobalPref('update.checked', DateTime.now().toIso8601String());
  final rel = await latestRelease();
  if (!force && store.globalPref('update.dismissed') == rel.version) return null;
  final app = AppUpdater.supported && compareVersions(await appVersion(), rel.version) < 0;
  var agents = 0;
  try {
    final up = await api.updates();
    if (up != null && up.canUpdate) {
      agents = up.agents.where((a) => a.online && compareVersions(a.version, rel.version) < 0).length;
    }
  } catch (_) {
    // hub injoignable : on ne parle que de l'appli
  }
  if (!app && agents == 0) return null;
  return UpdateNotice(rel, app: app, agents: agents);
}
