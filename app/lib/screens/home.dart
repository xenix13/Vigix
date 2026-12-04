import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';
import '../store.dart';
import '../account/account.dart';
import 'account.dart';
import 'add_site.dart';
import 'addresses.dart';
import 'notifications.dart';
import 'agents.dart';
import 'dashboard.dart';
import 'devices.dart';
import 'machines.dart';
import 'map.dart';
import 'logs.dart';
import 'backups.dart';
import 'reports.dart';
import 'security.dart';
import 'about.dart';
import '../update/update_check.dart';
import '../theme/palette.dart';
import '../widgets/logo.dart';
import '../push/service.dart';
import '../site_controller.dart';
import '../widgets/item_sheet.dart';
import 'welcome.dart';

/// Écran principal : sélecteur de site en haut, vue d'ensemble et agents en bas.
class HomeScreen extends StatefulWidget {
  final SiteStore store;
  final AccountService? account;
  const HomeScreen({super.key, required this.store, this.account});

  @override
  State<HomeScreen> createState() => _HomeScreenState();
}

class _HomeScreenState extends State<HomeScreen> {
  int _tab = 0;
  // Onglets : 0 accueil, 1 hôtes et appareils, 2 carte, 3 sécurité, 4 journaux.
  final _hostsSegment = ValueNotifier(0); // 0 hôtes, 1 appareils
  final _securityShown = ValueNotifier(false);
  final _logsShown = ValueNotifier(false);

  void _openTab(int i, {int? segment}) {
    setState(() => _tab = i);
    if (segment != null) _hostsSegment.value = segment;
    _securityShown.value = i == 3;
    _logsShown.value = i == 4;
  }

  SiteController? _ctrl;
  late final AccountService _account = widget.account ?? AccountService(store: widget.store);

  @override
  void initState() {
    super.initState();
    // Licence renouvelée à l'ouverture et transmise aux sites (silencieux, hors ligne compris).
    _renewLicense();
  }

  Future<void> _renewLicense() async {
    final store = widget.store;
    if (!store.loaded) {
      final ready = Completer<void>();
      void wait() {
        if (store.loaded && !ready.isCompleted) ready.complete();
      }

      store.addListener(wait);
      await ready.future;
      store.removeListener(wait);
    }
    await _account.startup();
  }

  /// Un contrôleur par site : recréé quand on change de site.
  SiteController _controllerFor(Site site) {
    if (_ctrl?.site.id != site.id) {
      _ctrl?.dispose();
      _ctrl = SiteController(site, widget.store);
      if (!site.demo) WidgetsBinding.instance.addPostFrameCallback((_) => _checkUpdates(_ctrl!));
    }
    return _ctrl!;
  }

  /// Nouvelle version : bandeau « Mettre à jour » (vérifié au plus deux fois par jour).
  Future<void> _checkUpdates(SiteController ctrl) async {
    UpdateNotice? notice;
    try {
      notice = await checkForUpdates(widget.store, ctrl.api);
    } catch (_) {
      return; // pas de réseau : on réessaiera plus tard
    }
    if (notice == null || !mounted || _ctrl != ctrl) return;
    final n = notice;
    final messenger = ScaffoldMessenger.of(context)..hideCurrentMaterialBanner();
    messenger.showMaterialBanner(
      MaterialBanner(
        leading: const Icon(Icons.system_update, color: Vx.accent),
        content: Text(n.message),
        actions: [
          TextButton(
            onPressed: () {
              messenger.hideCurrentMaterialBanner();
              widget.store.setGlobalPref('update.dismissed', n.release.version);
            },
            child: const Text('Plus tard'),
          ),
          FilledButton(
            onPressed: () {
              messenger.hideCurrentMaterialBanner();
              Navigator.of(context).push(MaterialPageRoute(builder: (_) => AboutScreen(api: ctrl.api)));
            },
            child: const Text('Mettre à jour'),
          ),
        ],
      ),
    );
  }

  @override
  void dispose() {
    _hostsSegment.dispose();
    _securityShown.dispose();
    _logsShown.dispose();
    _ctrl?.dispose();
    super.dispose();
  }

  Future<void> _addSite() async {
    final site = await Navigator.of(context).push<Site>(MaterialPageRoute(builder: (_) => const AddSiteScreen()));
    if (site == null) return;
    await widget.store.add(site);
    if (site.hasPush && mounted) {
      await PushService.resume(widget.store.sites.where((s) => s.hasPush && !s.demo).length);
      final running = await PushService.isRunning();
      if (!mounted || running) return;
      Navigator.of(context).push(MaterialPageRoute(builder: (_) => NotificationsScreen(store: widget.store)));
    }
  }

  /// Essaie l'accès distant pair-à-pair et dit ce qui coince.
  Future<void> _testRemote(Site site) async {
    final result = ValueNotifier<(bool?, String)>((null, 'Connexion au hub par Internet…'));
    unawaited(
      VigixApi(site)
          .testRemote()
          .then(
            (d) => result.value = (
              true,
              'Accès distant opérationnel : hub joint en ${(d.inMilliseconds / 1000).toStringAsFixed(1).replaceAll('.', ',')} s.',
            ),
          )
          .catchError((Object e) => result.value = (false, '$e')),
    );
    await showDialog<void>(
      context: context,
      builder: (ctx) => ValueListenableBuilder(
        valueListenable: result,
        builder: (_, v, _) => AlertDialog(
          icon: v.$1 == null
              ? const SizedBox(width: 28, height: 28, child: CircularProgressIndicator(strokeWidth: 3))
              : Icon(v.$1! ? Icons.check_circle : Icons.error_outline, color: v.$1! ? Vx.ok : Vx.critical),
          title: const Text('Accès distant'),
          content: Text(v.$2),
          actions: [TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Fermer'))],
        ),
      ),
    );
  }

  Future<void> _manageSite(Site site) async {
    final action = await showModalBottomSheet<String>(
      context: context,
      showDragHandle: true,
      builder: (ctx) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(
              title: Text(site.name, style: Theme.of(ctx).textTheme.titleMedium),
              subtitle: Text(site.demo ? 'Démonstration' : site.url),
            ),
            ListTile(
              leading: const Icon(Icons.edit_outlined),
              title: const Text('Renommer'),
              onTap: () => Navigator.pop(ctx, 'rename'),
            ),
            if (!site.demo)
              ListTile(
                leading: const Icon(Icons.lan_outlined),
                title: const Text('Adresses de connexion'),
                subtitle: Text('${site.urls.length} adresse(s) · accès hors de chez toi via VPN'),
                onTap: () => Navigator.pop(ctx, 'addresses'),
              ),
            if (!site.demo)
              ListTile(
                leading: const Icon(Icons.public),
                title: const Text('Tester l\'accès distant'),
                subtitle: Text(site.hasPush ? 'Comme si tu étais hors de chez toi' : 'Non activé pour ce site'),
                onTap: () => Navigator.pop(ctx, 'remote'),
              ),
            ListTile(
              leading: Icon(Icons.delete_outline, color: Theme.of(ctx).colorScheme.error),
              title: Text('Retirer ce site de l\'appli', style: TextStyle(color: Theme.of(ctx).colorScheme.error)),
              onTap: () => Navigator.pop(ctx, 'remove'),
            ),
          ],
        ),
      ),
    );
    if (!mounted) return;
    if (action == 'remote') {
      await _testRemote(site);
      return;
    }
    if (action == 'addresses') {
      await Navigator.of(context).push(
        MaterialPageRoute(
          builder: (_) => AddressesScreen(store: widget.store, site: site),
        ),
      );
      return;
    }
    if (action == 'rename') {
      final ctrl = TextEditingController(text: site.name);
      final name = await showDialog<String>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: const Text('Renommer le site'),
          content: TextField(
            controller: ctrl,
            autofocus: true,
            decoration: const InputDecoration(labelText: 'Nom'),
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Annuler')),
            FilledButton(onPressed: () => Navigator.pop(ctx, ctrl.text.trim()), child: const Text('Enregistrer')),
          ],
        ),
      );
      if (name != null && name.isNotEmpty) await widget.store.rename(site, name);
    } else if (action == 'remove') {
      await widget.store.remove(site);
      unawaited(_account.forgetSite(site)); // libère sa place dans l'abonnement
    }
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: widget.store,
      builder: (context, _) {
        final store = widget.store;
        if (!store.loaded) return const Scaffold(body: Center(child: CircularProgressIndicator()));
        final site = store.current;
        if (site == null) return WelcomeScreen(onAdd: _addSite, onDemo: () => store.add(demoSite()));
        final ctrl = _controllerFor(site);

        return Scaffold(
          appBar: AppBar(
            leading: const Padding(
              padding: EdgeInsets.only(left: 12),
              child: Center(child: VigixMark(size: 30)),
            ),
            leadingWidth: 48,
            titleSpacing: 4,
            title: _SitePicker(
              store: store,
              current: site,
              onAdd: _addSite,
              onManage: _manageSite,
              onAccount: () => Navigator.of(context).push(
                MaterialPageRoute(
                  builder: (_) => AccountScreen(account: _account, store: store),
                ),
              ),
            ),
            actions: [
              if (_tab == 0)
                IconButton(
                  tooltip: 'Personnaliser l\'accueil',
                  icon: const Icon(Icons.tune),
                  onPressed: () => showCustomizeSheet(context, ctrl),
                ),
              if (_tab == 3 || _tab == 4)
                IconButton(
                  tooltip: 'Actualiser',
                  icon: const Icon(Icons.refresh),
                  onPressed: () {
                    ctrl.refresh();
                    if (_tab == 3) {
                      _securityShown.value = false;
                      _securityShown.value = true;
                    }
                  },
                ),
            ],
          ),
          body: IndexedStack(
            index: _tab,
            children: [
              DashboardView(
                ctrl: ctrl,
                onOpenTab: (i) => switch (i) {
                  1 => _openTab(1, segment: 0),
                  3 => _openTab(1, segment: 1),
                  4 => _openTab(3),
                  5 => _openTab(4),
                  _ => _openTab(i),
                },
              ),
              HostsTab(ctrl: ctrl, segment: _hostsSegment),
              MapView(key: ValueKey('map-${site.id}'), ctrl: ctrl),
              SecurityScreen(
                key: ValueKey('security-${site.id}'),
                site: site,
                visible: _securityShown,
                onChanged: ctrl.refresh,
              ),
              LogsScreen(key: ValueKey('logs-${site.id}'), site: site, visible: _logsShown),
            ],
          ),
          bottomNavigationBar: ListenableBuilder(
            listenable: ctrl,
            builder: (context, _) {
              final results = ctrl.status?.results ?? const <Result>[];
              final sec = securityIssues(results);
              final logs = logIssues(results);
              Widget badge(IconData icon, List<Result> issues) => Badge(
                isLabelVisible: issues.isNotEmpty,
                label: Text('${issues.length}'),
                backgroundColor: issues.any((r) => r.status == Status.critical) ? Vx.critical : Vx.warning,
                child: Icon(icon),
              );
              return NavigationBar(
                selectedIndex: _tab,
                onDestinationSelected: _openTab,
                destinations: [
                  const NavigationDestination(
                    icon: Icon(Icons.space_dashboard_outlined),
                    selectedIcon: Icon(Icons.space_dashboard),
                    label: 'Accueil',
                  ),
                  const NavigationDestination(
                    icon: Icon(Icons.dns_outlined),
                    selectedIcon: Icon(Icons.dns),
                    label: 'Hôtes',
                  ),
                  const NavigationDestination(
                    icon: Icon(Icons.hub_outlined),
                    selectedIcon: Icon(Icons.hub),
                    label: 'Carte',
                  ),
                  NavigationDestination(
                    icon: badge(Icons.shield_outlined, sec),
                    selectedIcon: badge(Icons.shield, sec),
                    label: 'Sécurité',
                  ),
                  NavigationDestination(
                    icon: badge(Icons.receipt_long_outlined, logs),
                    selectedIcon: badge(Icons.receipt_long, logs),
                    label: 'Journaux',
                  ),
                ],
              );
            },
          ),
        );
      },
    );
  }
}

Site demoSite() => Site(
  id: 'demo-${DateTime.now().millisecondsSinceEpoch}',
  name: 'Maison (démo)',
  url: 'https://demo.vigix',
  token: '',
  fingerprint: '',
  demo: true,
);

/// Titre cliquable : bascule d'un site (client) à l'autre, comme une console cloud.
class _SitePicker extends StatelessWidget {
  final SiteStore store;
  final Site current;
  final VoidCallback onAdd;
  final ValueChanged<Site> onManage;
  final VoidCallback onAccount;
  const _SitePicker({
    required this.store,
    required this.current,
    required this.onAdd,
    required this.onManage,
    required this.onAccount,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return PopupMenuButton<Object>(
      tooltip: 'Changer de site',
      position: PopupMenuPosition.under,
      onSelected: (v) {
        if (v == 'add') {
          onAdd();
        } else if (v == 'notifs') {
          Navigator.of(context).push(MaterialPageRoute(builder: (_) => NotificationsScreen(store: store)));
        } else if (v == 'about') {
          Navigator.of(context).push(MaterialPageRoute(builder: (_) => AboutScreen(api: VigixApi(current))));
        } else if (v == 'manage') {
          onManage(current);
        } else if (v == 'stack') {
          Navigator.of(context).push(
            MaterialPageRoute(
              builder: (_) => Scaffold(
                appBar: AppBar(title: const Text('Pile d\'agents')),
                body: AgentsView(site: current),
              ),
            ),
          );
        } else if (v == 'reports') {
          Navigator.of(context).push(MaterialPageRoute(builder: (_) => ReportsScreen(api: VigixApi(current))));
        } else if (v == 'backups') {
          Navigator.of(context).push(MaterialPageRoute(builder: (_) => BackupsScreen(api: VigixApi(current))));
        } else if (v == 'account') {
          onAccount();
        } else if (v is Site) {
          store.select(v);
        }
      },
      itemBuilder: (_) => [
        for (final s in store.sites)
          PopupMenuItem(
            value: s,
            child: Row(
              children: [
                Icon(
                  s.id == current.id ? Icons.radio_button_checked : Icons.radio_button_off,
                  size: 18,
                  color: s.id == current.id ? theme.colorScheme.primary : null,
                ),
                const SizedBox(width: 12),
                Expanded(child: Text(s.name, overflow: TextOverflow.ellipsis)),
              ],
            ),
          ),
        const PopupMenuDivider(),
        const PopupMenuItem(
          value: 'add',
          child: Row(children: [Icon(Icons.add, size: 18), SizedBox(width: 12), Text('Ajouter un site')]),
        ),
        const PopupMenuItem(
          value: 'notifs',
          child: Row(
            children: [Icon(Icons.notifications_outlined, size: 18), SizedBox(width: 12), Text('Notifications')],
          ),
        ),
        const PopupMenuItem(
          value: 'about',
          child: Row(
            children: [Icon(Icons.system_update_outlined, size: 18), SizedBox(width: 12), Text('Mises à jour')],
          ),
        ),
        const PopupMenuItem(
          value: 'account',
          child: Row(
            children: [Icon(Icons.account_circle_outlined, size: 18), SizedBox(width: 12), Text('Mon compte')],
          ),
        ),
        const PopupMenuItem(
          value: 'reports',
          child: Row(children: [Icon(Icons.summarize_outlined, size: 18), SizedBox(width: 12), Text('Rapports')]),
        ),
        const PopupMenuItem(
          value: 'backups',
          child: Row(children: [Icon(Icons.backup_outlined, size: 18), SizedBox(width: 12), Text('Sauvegardes')]),
        ),
        const PopupMenuItem(
          value: 'stack',
          child: Row(children: [Icon(Icons.layers_outlined, size: 18), SizedBox(width: 12), Text('Pile d\'agents')]),
        ),
        const PopupMenuItem(
          value: 'manage',
          child: Row(children: [Icon(Icons.tune, size: 18), SizedBox(width: 12), Text('Gérer ce site')]),
        ),
      ],
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Flexible(
            child: Text(current.name, overflow: TextOverflow.ellipsis, style: theme.textTheme.titleLarge),
          ),
          const SizedBox(width: 4),
          const Icon(Icons.expand_more),
        ],
      ),
    );
  }
}

/// Onglet Hôtes : les machines avec agent, et les appareils surveillés à côté.
class HostsTab extends StatelessWidget {
  final SiteController ctrl;
  final ValueNotifier<int> segment;
  const HostsTab({super.key, required this.ctrl, required this.segment});

  @override
  Widget build(BuildContext context) => ValueListenableBuilder(
    valueListenable: segment,
    builder: (context, i, _) => Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 4, 16, 4),
          child: SizedBox(
            width: double.infinity,
            child: SegmentedButton<int>(
              segments: const [
                ButtonSegment(value: 0, icon: Icon(Icons.dns_outlined), label: Text('Hôtes')),
                ButtonSegment(value: 1, icon: Icon(Icons.router_outlined), label: Text('Appareils')),
              ],
              selected: {i},
              showSelectedIcon: false,
              onSelectionChanged: (s) => segment.value = s.first,
            ),
          ),
        ),
        Expanded(
          child: IndexedStack(
            index: i,
            children: [
              MachinesView(ctrl: ctrl),
              DevicesView(ctrl: ctrl),
            ],
          ),
        ),
      ],
    ),
  );
}
