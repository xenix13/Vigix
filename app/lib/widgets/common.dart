import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';
import '../theme/palette.dart';
import '../i18n.dart';

/// Nom lisible de chaque module de l'agent.
String moduleName(String check) => switch (check) {
  'resources' => tr('Ressources'),
  'docker' => tr('Conteneurs Docker'),
  'proxmox' => 'Proxmox',
  'hyperv' => 'Hyper-V',
  'snmp' => 'SNMP',
  'smart' => tr('Santé des disques'),
  'mises à jour' => tr('Mises à jour'),
  'services' => tr('Services Windows'),
  'cible' => tr('Appareils'),
  'journaux' => tr('Journaux'),
  'protect' => tr('Sécurité du réseau'),
  'vigix' => tr('Agent Vigix (sa propre consommation)'),
  _ => check,
};

IconData moduleIcon(String check) => switch (check) {
  'resources' => Icons.speed,
  'docker' => Icons.view_in_ar_outlined,
  'proxmox' => Icons.layers_outlined,
  'hyperv' => Icons.layers_outlined,
  'snmp' => Icons.settings_ethernet,
  'smart' => Icons.album_outlined,
  'mises à jour' => Icons.system_update_alt,
  'services' => Icons.settings_applications_outlined,
  'journaux' => Icons.receipt_long_outlined,
  'protect' => Icons.shield_outlined,
  'vigix' => Icons.eco_outlined,
  _ => Icons.circle_outlined,
};

class SectionTitle extends StatelessWidget {
  final String text;
  final String? trailing;
  const SectionTitle(this.text, {super.key, this.trailing});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    return Padding(
      padding: const EdgeInsets.fromLTRB(4, 24, 4, 10),
      child: Row(
        children: [
          Expanded(
            child: Text(text, style: t.titleMedium?.copyWith(fontWeight: FontWeight.w600)),
          ),
          if (trailing != null) Text(trailing!, style: t.bodySmall),
        ],
      ),
    );
  }
}

/// Pastille d'état colorée.
class StatusDot extends StatelessWidget {
  final Status status;
  final double size;
  const StatusDot(this.status, {super.key, this.size = 10});

  @override
  Widget build(BuildContext context) => Container(
    width: size,
    height: size,
    decoration: BoxDecoration(color: status.color, shape: BoxShape.circle),
  );
}

class ResultTile extends StatelessWidget {
  final Result result;
  final String hubHost;
  final bool showMachine;
  final bool boxed;
  final Widget? trailing;
  final VoidCallback? onTap;
  const ResultTile({
    super.key,
    required this.result,
    required this.hubHost,
    this.showMachine = false,
    this.boxed = false,
    this.trailing,
    this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final origin = result.check == 'cible' ? tr('Appareil du réseau') : result.agentOr(hubHost);
    // Élément sans alerte : sa panne est affichée en gris, sans couleur d'alarme.
    final color = result.muted && result.status != Status.ok ? Status.unknown.color : result.status.color;
    final tile = ListTile(
      dense: !boxed,
      onTap: onTap,
      leading: Icon(result.status.icon, color: color),
      title: Text(result.shortTarget),
      subtitle: Text(showMachine ? '$origin · ${result.message}' : result.message),
      trailing:
          trailing ??
          (result.muted
              ? Tooltip(
                  message: tr('Sans alerte'),
                  child: Icon(Icons.notifications_off_outlined, size: 18, color: Status.unknown.color),
                )
              : null),
    );
    if (!boxed) return tile;
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: Card(child: tile),
    );
  }
}

/// Fonction réservée à une offre payante : explication à la place d'une erreur.
class LockedPanel extends StatelessWidget {
  final LockedFeature locked;
  const LockedPanel(this.locked, {super.key});

  @override
  Widget build(BuildContext context) => Center(
    child: Padding(
      padding: const EdgeInsets.all(32),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          const Icon(Icons.lock_outline, size: 44, color: Vx.accent),
          const SizedBox(height: 14),
          Text(switch (locked.feature) {
            'reports' || 'backups' => tr('Offre Entreprise'),
            _ => tr('Offre Pro'),
          }, style: Theme.of(context).textTheme.titleMedium),
          const SizedBox(height: 8),
          Text(
            locked.message,
            textAlign: TextAlign.center,
            style: const TextStyle(color: Vx.muted, height: 1.4),
          ),
          const SizedBox(height: 8),
          Text(
            tr('Essai gratuit de 15 jours depuis Compte, puis l\'abonnement se choisit au même endroit.'),
            textAlign: TextAlign.center,
            style: TextStyle(color: Vx.dim, fontSize: 12),
          ),
        ],
      ),
    ),
  );
}

/// Erreur en ligne : texte rouge, ou panneau d'offre si la fonction n'est pas incluse.
class ErrorText extends StatelessWidget {
  final Object error;
  const ErrorText(this.error, {super.key});

  @override
  Widget build(BuildContext context) => error is LockedFeature
      ? LockedPanel(error as LockedFeature)
      : Text('$error', style: Theme.of(context).textTheme.bodyMedium?.copyWith(color: Vx.critical));
}

class ErrorView extends StatelessWidget {
  final Object? error;
  final VoidCallback onRetry;
  const ErrorView({super.key, required this.error, required this.onRetry});

  @override
  Widget build(BuildContext context) => error is LockedFeature
      ? LockedPanel(error as LockedFeature)
      : Center(
          child: Padding(
            padding: const EdgeInsets.all(32),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(Icons.cloud_off, size: 48, color: Theme.of(context).colorScheme.error),
                const SizedBox(height: 16),
                Text(tr('Impossible de joindre le site'), style: Theme.of(context).textTheme.titleMedium),
                const SizedBox(height: 8),
                Text('$error', textAlign: TextAlign.center),
                const SizedBox(height: 8),
                Text(tr('Hors du réseau local ? Connecte-toi d\'abord au VPN du site.'), textAlign: TextAlign.center),
                const SizedBox(height: 20),
                FilledButton.tonal(onPressed: onRetry, child: Text(tr('Réessayer'))),
              ],
            ),
          ),
        );
}

class StaleBanner extends StatelessWidget {
  final Object error;
  const StaleBanner({super.key, required this.error});

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(bottom: 10),
    child: Card(
      color: Theme.of(context).colorScheme.errorContainer,
      child: ListTile(
        leading: const Icon(Icons.sync_problem),
        title: Text(tr('Dernières données connues')),
        subtitle: Text('$error'),
      ),
    ),
  );
}

/// Chargement / erreur communs à tous les onglets.
Widget? loadingOrError(bool loading, SiteStatus? status, Object? error, VoidCallback retry) {
  if (loading) return const Center(child: CircularProgressIndicator());
  if (status == null) return ErrorView(error: error, onRetry: retry);
  return null;
}
