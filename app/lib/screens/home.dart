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
import 'history.dart';
import 'log_rules.dart';
import '../update/update_check.dart';
import '../theme/palette.dart';
import '../widgets/logo.dart';
import '../push/service.dart';
import '../site_controller.dart';
import '../widgets/item_sheet.dart';
import 'welcome.dart';
import '../i18n.dart';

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
            child: Text(tr('Plus tard')),
          ),
          FilledButton(
            onPressed: () {
              messenger.hideCurrentMaterialBanner();
              Navigator.of(context).push(MaterialPageRoute(builder: (_) => AboutScreen(api: ctrl.api)));
            },
            child: Text(tr('Mettre à jour')),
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
    final result = ValueNotifier<(bool?, String)>((null, tr('Connexion au hub par Internet…')));
    unawaited(
      VigixApi(site)
          .testRemote()
          .then(
            (d) => result.value = (
              true,
              tr('Accès distant opérationnel : hub joint en {0} s.', [decimal((d.inMilliseconds / 1000), 1)]),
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
          title: Text(tr('Accès distant')),
          content: Text(v.$2),
          actions: [TextButton(onPressed: () => Navigator.pop(ctx), child: Text(tr('Fermer')))],
        ),
      ),
    );
  }

  /// Langue des agents du site : messages des éléments, alertes, rapports et journal de l'agent.
  Future<void> _siteLanguage(Site site) async {
    final api = VigixApi(site);
    final messenger = ScaffoldMessenger.of(context);
    String? current;
    try {
      current = await api.language();
    } catch (_) {}
    if (!mounted) return;
    if (current == null) {
      messenger.showSnackBar(SnackBar(content: Text(tr('Hub injoignable ou agent trop ancien : mets-le à jour.'))));
      return;
    }
    final choice = await showDialog<String>(
      context: context,
      builder: (ctx) => SimpleDialog(
        title: Text(tr('Langue des alertes et des messages')),
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(24, 0, 24, 8),
            child: Text(
              tr('Les agents écrivent dans cette langue : état des éléments, notifications, e-mails, rapports PDF.'),
            ),
          ),
          for (final e in appLanguages.entries)
            ListTile(
              key: Key('site-lang-${e.key}'),
              leading: Icon(current == e.key ? Icons.radio_button_checked : Icons.radio_button_unchecked),
              title: Text(e.value),
              onTap: () => Navigator.pop(ctx, e.key),
            ),
        ],
      ),
    );
    if (choice == null || choice == current) return;
    try {
      final failed = await api.setLanguage(choice);
      messenger.showSnackBar(
        SnackBar(
          content: Text(
            failed.isEmpty
                ? tr('Langue réglée sur tous les agents du site.')
                : tr('Réglée, sauf sur : {0} (injoignable ou trop ancien).', [failed.join(', ')]),
          ),
        ),
      );
    } catch (e) {
      messenger.showSnackBar(SnackBar(content: Text('$e')));
    }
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
              subtitle: Text(
                site.demo
                    ? tr('Démonstration')
                    : site.publicIp.isEmpty
                    ? site.url
                    : tr('IP publique {0} · locale {1}', [site.publicIp, Uri.parse(site.url).authority]),
              ),
            ),
            ListTile(
              leading: const Icon(Icons.edit_outlined),
              title: Text(tr('Renommer')),
              onTap: () => Navigator.pop(ctx, 'rename'),
            ),
            if (!site.demo)
              ListTile(
                leading: const Icon(Icons.lan_outlined),
                title: Text(tr('Adresses de connexion')),
                subtitle: Text(tr('{0} adresse(s) · accès hors de chez toi via VPN', [site.urls.length])),
                onTap: () => Navigator.pop(ctx, 'addresses'),
              ),
            ListTile(
              key: const Key('site-language'),
              leading: const Icon(Icons.translate),
              title: Text(tr('Langue des alertes et des messages')),
              subtitle: Text(tr('Choisie sur les agents du site, pour tous les utilisateurs')),
              onTap: () => Navigator.pop(ctx, 'language'),
            ),
            if (!site.demo)
              ListTile(
                leading: const Icon(Icons.public),
                title: Text(tr('Tester l\'accès distant')),
                subtitle: Text(site.hasPush ? tr('Comme si tu étais hors de chez toi') : tr('Non activé pour ce site')),
                onTap: () => Navigator.pop(ctx, 'remote'),
              ),
            ListTile(
              leading: Icon(Icons.delete_outline, color: Theme.of(ctx).colorScheme.error),
              title: Text(tr('Retirer ce site de l\'appli'), style: TextStyle(color: Theme.of(ctx).colorScheme.error)),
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
    if (action == 'language') {
      await _siteLanguage(site);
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
          title: Text(tr('Renommer le site')),
          content: TextField(
            controller: ctrl,
            autofocus: true,
            decoration: InputDecoration(labelText: tr('Nom')),
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx), child: Text(tr('Annuler'))),
            FilledButton(onPressed: () => Navigator.pop(ctx, ctrl.text.trim()), child: Text(tr('Enregistrer'))),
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
          drawer: _MainDrawer(
            site: site,
            store: store,
            onSwitch: () => showSiteSwitcher(context, store: store, onAdd: _addSite, onManage: _manageSite),
            onAdd: _addSite,
            onManage: () => _manageSite(site),
            onAccount: () => Navigator.of(context).push(
              MaterialPageRoute(
                builder: (_) => AccountScreen(account: _account, store: store),
              ),
            ),
          ),
          appBar: AppBar(
            leading: Builder(
              builder: (ctx) => IconButton(
                tooltip: 'Menu',
                icon: const Icon(Icons.menu),
                onPressed: () => Scaffold.of(ctx).openDrawer(),
              ),
            ),
            titleSpacing: 0,
            title: _SitePicker(store: store, current: site, onAdd: _addSite, onManage: _manageSite),
            actions: [
              if (_tab == 0)
                IconButton(
                  tooltip: tr('Personnaliser l\'accueil'),
                  icon: const Icon(Icons.tune),
                  onPressed: () => showCustomizeSheet(context, ctrl),
                ),
              if (_tab == 3 || _tab == 4)
                IconButton(
                  tooltip: tr('Actualiser'),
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
                  NavigationDestination(
                    icon: Icon(Icons.space_dashboard_outlined),
                    selectedIcon: Icon(Icons.space_dashboard),
                    label: tr('Accueil'),
                  ),
                  NavigationDestination(
                    icon: Icon(Icons.dns_outlined),
                    selectedIcon: Icon(Icons.dns),
                    label: tr('Hôtes'),
                  ),
                  NavigationDestination(
                    icon: Icon(Icons.hub_outlined),
                    selectedIcon: Icon(Icons.hub),
                    label: tr('Carte'),
                  ),
                  NavigationDestination(
                    icon: badge(Icons.shield_outlined, sec),
                    selectedIcon: badge(Icons.shield, sec),
                    label: tr('Sécurité'),
                  ),
                  NavigationDestination(
                    icon: badge(Icons.receipt_long_outlined, logs),
                    selectedIcon: badge(Icons.receipt_long, logs),
                    label: tr('Journaux'),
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
  name: tr('Maison (démo)'),
  url: 'https://demo.vigix',
  token: '',
  fingerprint: '',
  demo: true,
);

/// Titre cliquable : ouvre le sélecteur de sites (avec recherche).
class _SitePicker extends StatelessWidget {
  final SiteStore store;
  final Site current;
  final VoidCallback onAdd;
  final ValueChanged<Site> onManage;
  const _SitePicker({required this.store, required this.current, required this.onAdd, required this.onManage});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Semantics(
      button: true,
      label: tr('Site {0}, changer de site', [current.name]),
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: () => showSiteSwitcher(context, store: store, onAdd: onAdd, onManage: onManage),
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: 6, horizontal: 4),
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
        ),
      ),
    );
  }
}

/// Texte de recherche : minuscules, sans accents.
String fold(String s) {
  const from = 'àâäáãåçéèêëíìîïñóòôöõúùûüýÿœæ';
  const to = 'aaaaaaceeeeiiiinooooouuuuyy';
  final b = StringBuffer();
  for (final ch in s.toLowerCase().split('')) {
    final i = from.indexOf(ch);
    b.write(i < 0 ? ch : (i < to.length ? to[i] : (ch == 'œ' ? 'oe' : 'ae')));
  }
  return b.toString();
}

/// Sites correspondant à [query] (nom ou adresse), le site courant en tête puis par nom.
List<Site> filterSites(List<Site> sites, String query, String currentId) {
  final q = fold(query.trim());
  final out =
      sites
          .where((s) => q.isEmpty || fold(s.name).contains(q) || fold(s.url).contains(q) || s.publicIp.contains(q))
          .toList()
        ..sort((a, b) {
          if (a.id == currentId) return -1;
          if (b.id == currentId) return 1;
          return fold(a.name).compareTo(fold(b.name));
        });
  return out;
}

/// Sélecteur de sites : recherche dès qu'il y en a plusieurs, gestion de chaque site.
Future<void> showSiteSwitcher(
  BuildContext context, {
  required SiteStore store,
  required VoidCallback onAdd,
  required ValueChanged<Site> onManage,
}) {
  final query = ValueNotifier('');
  return showModalBottomSheet<void>(
    context: context,
    showDragHandle: true,
    isScrollControlled: true,
    builder: (ctx) => DraggableScrollableSheet(
      expand: false,
      initialChildSize: store.sites.length > 5 ? 0.85 : 0.5,
      maxChildSize: 0.95,
      builder: (ctx, scroll) => ValueListenableBuilder(
        valueListenable: query,
        builder: (ctx, q, _) {
          final current = store.current?.id ?? '';
          final list = filterSites(store.sites, q, current);
          final t = Theme.of(ctx).textTheme;
          return Padding(
            padding: EdgeInsets.only(bottom: MediaQuery.of(ctx).viewInsets.bottom),
            child: ListView(
              controller: scroll,
              children: [
                Padding(
                  padding: const EdgeInsets.fromLTRB(20, 0, 12, 8),
                  child: Row(
                    children: [
                      Expanded(
                        child: Text(
                          tr('Sites ({0})', [store.sites.length]),
                          style: t.titleMedium?.copyWith(fontWeight: FontWeight.w600),
                        ),
                      ),
                      TextButton.icon(
                        icon: const Icon(Icons.add),
                        label: Text(tr('Ajouter')),
                        onPressed: () {
                          Navigator.pop(ctx);
                          onAdd();
                        },
                      ),
                    ],
                  ),
                ),
                if (store.sites.length > 3)
                  Padding(
                    padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
                    child: TextField(
                      key: const Key('site-search'),
                      autofocus: store.sites.length > 8,
                      onChanged: (v) => query.value = v,
                      textInputAction: TextInputAction.search,
                      decoration: InputDecoration(
                        prefixIcon: Icon(Icons.search),
                        hintText: tr('Rechercher un site (nom ou adresse)'),
                        border: OutlineInputBorder(),
                        isDense: true,
                      ),
                    ),
                  ),
                if (list.isEmpty)
                  Padding(
                    padding: const EdgeInsets.all(24),
                    child: Text(tr('Aucun site ne correspond à « {0} ».', [q]), textAlign: TextAlign.center),
                  ),
                for (final s in list)
                  ListTile(
                    leading: Icon(
                      s.id == current ? Icons.radio_button_checked : Icons.radio_button_off,
                      color: s.id == current ? Theme.of(ctx).colorScheme.primary : null,
                    ),
                    title: Text(s.name, maxLines: 1, overflow: TextOverflow.ellipsis),
                    subtitle: Text(
                      s.demo ? tr('Démonstration') : s.shownAddress,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                    selected: s.id == current,
                    trailing: IconButton(
                      tooltip: tr('Gérer {0}', [s.name]),
                      icon: const Icon(Icons.more_vert),
                      onPressed: () {
                        Navigator.pop(ctx);
                        onManage(s);
                      },
                    ),
                    onTap: () {
                      Navigator.pop(ctx);
                      if (s.id != current) store.select(s);
                    },
                  ),
              ],
            ),
          );
        },
      ),
    ),
  ).whenComplete(query.dispose);
}

/// Menu latéral : ce qui concerne le site affiché, puis l'appli.
class _MainDrawer extends StatelessWidget {
  final Site site;
  final SiteStore store;
  final VoidCallback onSwitch;
  final VoidCallback onAdd;
  final VoidCallback onManage;
  final VoidCallback onAccount;
  const _MainDrawer({
    required this.site,
    required this.store,
    required this.onSwitch,
    required this.onAdd,
    required this.onManage,
    required this.onAccount,
  });

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    void open(Widget screen) {
      Navigator.pop(context); // ferme le menu
      Navigator.of(context).push(MaterialPageRoute(builder: (_) => screen));
    }

    void run(VoidCallback f) {
      Navigator.pop(context);
      f();
    }

    Widget section(String title) => Padding(
      padding: const EdgeInsets.fromLTRB(28, 16, 16, 6),
      child: Text(title.toUpperCase(), style: t.labelSmall?.copyWith(color: Vx.muted, letterSpacing: 1.1)),
    );
    Widget item(IconData icon, String label, VoidCallback onTap, {String? hint}) => ListTile(
      leading: Icon(icon),
      title: Text(label),
      subtitle: hint == null ? null : Text(hint, maxLines: 1, overflow: TextOverflow.ellipsis),
      onTap: onTap,
      contentPadding: const EdgeInsets.symmetric(horizontal: 24),
    );
    final api = VigixApi(site);

    return Drawer(
      child: SafeArea(
        child: ListView(
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(24, 12, 16, 4),
              child: Row(
                children: [
                  const VigixMark(size: 30),
                  const SizedBox(width: 10),
                  Text('Vigix', style: t.titleLarge?.copyWith(fontWeight: FontWeight.w700)),
                ],
              ),
            ),
            ListTile(
              key: const Key('drawer-site'),
              contentPadding: const EdgeInsets.symmetric(horizontal: 24),
              leading: const Icon(Icons.apartment_outlined),
              title: Text(site.name, maxLines: 1, overflow: TextOverflow.ellipsis),
              subtitle: Text(
                store.sites.length > 1 ? tr('Changer de site ({0})', [store.sites.length]) : tr('Changer de site'),
              ),
              trailing: const Icon(Icons.swap_horiz),
              onTap: () => run(onSwitch),
            ),
            const Divider(),
            section(tr('Ce site')),
            item(Icons.history, tr('Historique des incidents'), () => open(HistoryScreen(api: api))),
            item(Icons.backup_outlined, tr('Sauvegardes'), () => open(BackupsScreen(api: api))),
            item(
              Icons.summarize_outlined,
              tr('Rapports'),
              () => open(ReportsScreen(api: api)),
              hint: tr('Rapport mensuel PDF'),
            ),
            item(
              Icons.rule,
              tr('Classement des journaux'),
              () => open(LogRulesScreen(api: api)),
              hint: tr('Catégories et règles'),
            ),
            item(
              Icons.layers_outlined,
              tr('Agents et mises à jour'),
              () => open(
                Scaffold(
                  appBar: AppBar(title: Text(tr('Agents et mises à jour'))),
                  body: AgentsView(site: site),
                ),
              ),
              hint: tr('Pile d\'agents, versions'),
            ),
            item(Icons.tune, tr('Gérer ce site'), () => run(onManage), hint: tr('Nom, adresses, accès distant')),
            const Divider(),
            section(tr('Application')),
            item(
              Icons.translate,
              tr('Langue'),
              () => run(() => showLanguagePicker(context, store)),
              hint: store.language.isEmpty
                  ? tr('Automatique ({0})', [appLanguages[appLang.value]])
                  : appLanguages[store.language],
            ),
            item(Icons.notifications_outlined, 'Notifications', () => open(NotificationsScreen(store: store))),
            item(
              Icons.account_circle_outlined,
              tr('Mon compte'),
              () => run(onAccount),
              hint: tr('Abonnement, licences'),
            ),
            item(Icons.system_update_outlined, tr('Mises à jour de l\'appli'), () => open(AboutScreen(api: api))),
            item(Icons.add_business_outlined, tr('Ajouter un site'), () => run(onAdd)),
          ],
        ),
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
              segments: [
                ButtonSegment(value: 0, icon: Icon(Icons.dns_outlined), label: Text(tr('Hôtes'))),
                ButtonSegment(value: 1, icon: Icon(Icons.router_outlined), label: Text(tr('Appareils'))),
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

/// Choix de la langue de l'appli : celle du téléphone, ou une langue fixe.
Future<void> showLanguagePicker(BuildContext context, SiteStore store) async {
  final choice = await showDialog<String>(
    context: context,
    builder: (ctx) => SimpleDialog(
      title: Text(tr('Langue')),
      children: [
        for (final e in {'': tr('Langue du téléphone'), ...appLanguages}.entries)
          ListTile(
            key: Key('lang-${e.key}'),
            leading: Icon(store.language == e.key ? Icons.radio_button_checked : Icons.radio_button_unchecked),
            title: Text(e.value),
            onTap: () => Navigator.pop(ctx, e.key),
          ),
      ],
    ),
  );
  if (choice != null && choice != store.language) await store.setLanguage(choice);
}
