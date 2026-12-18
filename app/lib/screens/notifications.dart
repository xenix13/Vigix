import 'package:material_ui/material_ui.dart';

import '../push/service.dart';
import '../store.dart';
import '../i18n.dart';

/// Réglage des notifications de l'appli : un interrupteur, et l'état de chaque site.
class NotificationsScreen extends StatefulWidget {
  final SiteStore store;
  const NotificationsScreen({super.key, required this.store});

  @override
  State<NotificationsScreen> createState() => _NotificationsScreenState();
}

class _NotificationsScreenState extends State<NotificationsScreen> {
  bool _on = false;
  bool _busy = true;

  int get _pushSites => widget.store.sites.where((s) => s.hasPush && !s.demo).length;

  @override
  void initState() {
    super.initState();
    PushService.isRunning().then((r) {
      if (mounted) {
        setState(() {
          _on = r;
          _busy = false;
        });
      }
    });
  }

  Future<void> _toggle(bool v) async {
    setState(() => _busy = true);
    String? err;
    if (v) {
      err = await PushService.enable(_pushSites);
    } else {
      await PushService.disable();
    }
    final running = await PushService.isRunning();
    if (!mounted) return;
    setState(() {
      _on = running;
      _busy = false;
    });
    if (err != null) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(err)));
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final sites = widget.store.sites.where((s) => !s.demo).toList();
    return Scaffold(
      appBar: AppBar(title: const Text('Notifications')),
      body: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          if (!PushService.supported && !PushService.desktop)
            Card(
              child: ListTile(
                leading: Icon(Icons.info_outline),
                title: Text(tr('Disponible sur Android pour l\'instant')),
                subtitle: Text(
                  tr('Sur iPhone, les notifications passeront par le service d\'Apple (publication sur l\'App Store).'),
                ),
              ),
            )
          else
            Card(
              child: SwitchListTile(
                secondary: Icon(_on ? Icons.notifications_active : Icons.notifications_off_outlined),
                title: Text(
                  PushService.desktop
                      ? tr('Recevoir les alertes sur ce PC')
                      : tr('Recevoir les alertes sur ce téléphone'),
                ),
                subtitle: Text(
                  PushService.desktop
                      ? tr('Notifications de Windows, tant que l\'appli est ouverte (même réduite).')
                      : _on
                      ? tr('Vigix veille en arrière-plan, même appli fermée, chez toi comme dehors.')
                      : tr('Les alertes de tes sites s\'afficheront ici, sans autre appli.'),
                ),
                value: _on,
                onChanged: _busy || _pushSites == 0 ? null : _toggle,
              ),
            ),
          const SizedBox(height: 20),
          Text('Sites', style: t.titleSmall),
          const SizedBox(height: 8),
          Card(
            child: Column(
              children: [
                if (sites.isEmpty) ListTile(title: Text(tr('Aucun site connecté.'))),
                for (final s in sites)
                  ListTile(
                    leading: Icon(
                      s.hasPush ? Icons.check_circle : Icons.qr_code_2,
                      color: s.hasPush ? Colors.green : null,
                    ),
                    title: Text(s.name),
                    subtitle: Text(
                      s.hasPush
                          ? tr('Canal chiffré actif')
                          : tr(
                              'Appairé avant cette fonction : relance « vigix pair » sur le hub et rescanne le QR code.',
                            ),
                    ),
                  ),
              ],
            ),
          ),
          const SizedBox(height: 20),
          Text(
            tr(
              'Comment ça marche : le hub publie chaque alerte chiffrée sur un canal secret ; l\'appli l\'écoute et la déchiffre avec la clé reçue par le QR code. Le serveur relais (ntfy.sh par défaut) ne voit que des données illisibles. Android affiche une petite notification permanente tant que Vigix veille.',
            ),
            style: t.bodySmall,
          ),
        ],
      ),
    );
  }
}
