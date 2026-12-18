import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';
import 'package:url_launcher/url_launcher.dart';

import '../account/account.dart';
import '../api.dart';
import '../models.dart';
import '../store.dart';
import '../theme/palette.dart';
import '../i18n.dart';

String _date(DateTime d) => '${d.day.toString().padLeft(2, '0')}/${d.month.toString().padLeft(2, '0')}/${d.year}';

/// « Mon compte » : connexion, abonnement, synchronisation des sites, licence.
class AccountScreen extends StatefulWidget {
  final AccountService account;
  final SiteStore store;
  const AccountScreen({super.key, required this.account, required this.store});

  @override
  State<AccountScreen> createState() => _AccountScreenState();
}

class _AccountScreenState extends State<AccountScreen> {
  bool _busy = false;
  String? _busyText;
  String? _error;
  String? _info;
  Map<String, SiteLicense?> _sites = {};
  SiteCoverage? _coverage;
  List<PlanOffer> _plans = [];
  bool _paying = false; // page de paiement ouverte dans le navigateur
  late final AppLifecycleListener _life = AppLifecycleListener(onResume: _back);

  AccountService get _acc => widget.account;

  @override
  void initState() {
    super.initState();
    _acc.addListener(_changed);
    _life;
    if (_acc.signedIn) {
      _loadSites();
      _acc.refreshSubscription().catchError((_) => _acc.subscription);
      _loadPlans();
    }
  }

  bool _plansAsked = false;
  void _loadPlans() {
    if (_plansAsked) return;
    _plansAsked = true;
    _acc.plans().then(
      (p) {
        if (mounted) setState(() => _plans = p);
      },
      onError: (_) {
        _plansAsked = false;
      },
    );
  }

  @override
  void dispose() {
    _life.dispose();
    _acc.removeListener(_changed);
    super.dispose();
  }

  /// Ouvre une page Stripe dans le navigateur.
  Future<void> _openStripe(Future<String> Function() url, {bool payment = false}) => _run(() async {
    final u = Uri.parse(await url());
    if (!await launchUrl(u, mode: LaunchMode.externalApplication)) {
      throw AccountException(tr('Impossible d\'ouvrir le navigateur.'));
    }
    _paying = true;
  }, done: payment ? tr('Termine le paiement dans le navigateur, puis reviens ici.') : null);

  /// Retour dans l'appli après la page Stripe.
  void _back() {
    if (!_paying || !mounted) return;
    _paying = false;
    _run(
      () async {
        final changed = await _acc.afterPayment();
        await _loadSites();
        if (!changed) {
          throw AccountException(
            tr('Aucun changement pour l\'instant. Si tu as payé, rouvre cet écran dans une minute.'),
          );
        }
      },
      busy: tr('Vérification du paiement…'),
      done: tr('Offre {0} active, transmise à tes sites.', [planName(_acc.subscription.plan)]),
    );
  }

  void _changed() {
    if (_acc.signedIn) _loadPlans(); // connexion faite depuis cet écran
    if (mounted) setState(() {});
  }

  Future<bool> _run(Future<void> Function() f, {String? busy, String? done}) async {
    setState(() {
      _busy = true;
      _busyText = busy;
      _error = null;
      _info = null;
    });
    var ok = true;
    try {
      await f();
      _info = done;
    } catch (e) {
      _error = '$e';
      ok = false;
    }
    if (mounted) setState(() => _busy = false);
    return ok;
  }

  Future<void> _loadSites() async {
    final out = <String, SiteLicense?>{};
    for (final s in widget.store.sites.where((s) => !s.demo)) {
      try {
        out[s.id] = await VigixApi(s).license();
      } catch (_) {
        out[s.id] = null;
      }
    }
    SiteCoverage? cov;
    if (_acc.signedIn) {
      try {
        cov = await _acc.coverage();
      } catch (_) {}
    }
    if (mounted) {
      setState(() {
        _sites = out;
        _coverage = cov;
      });
    }
  }

  /// Nombre d'agents (et, à l'achat, mois ou année).
  Future<(int, bool)?> _askAgents(PlanOffer offer, int initial, {bool period = false}) => showDialog<(int, bool)>(
    context: context,
    builder: (_) => _AgentsDialog(offer: offer, initial: initial, choosePeriod: period),
  );

  Future<void> _pick(PlanOffer o) async {
    final hosts = widget.store.sites.where((s) => !s.demo).length;
    final r = await _askAgents(o, o.included > hosts ? o.included : hosts, period: true);
    if (r == null) return;
    await _openStripe(() => _acc.checkoutUrl(o.plan, agents: r.$1, year: r.$2), payment: true);
  }

  Future<void> _changeAgents() async {
    final sub = _acc.subscription;
    final offer = _plans.where((p) => p.plan == sub.plan).firstOrNull ?? _offerFor(sub.plan);
    final r = await _askAgents(offer, sub.agents);
    if (r == null || r.$1 == sub.agents) return;
    await _run(
      () async {
        await _acc.setAgents(r.$1);
        await _loadSites();
      },
      busy: tr('Mise à jour de l\'abonnement…'),
      done: tr('Abonnement : {0} agents. Licences transmises.', [r.$1]),
    );
  }

  /// Offre affichée quand le paiement en ligne n'est pas ouvert (activation manuelle).
  PlanOffer _offerFor(String plan) => plan == 'enterprise'
      ? const PlanOffer(plan: 'enterprise', priceEur: 29, included: 10, extraEur: 3, multiSite: true)
      : const PlanOffer(plan: 'pro', priceEur: 9, included: 5, extraEur: 2.5);

  Future<void> _toggleCover(Site s, bool cover) => _run(() async {
    final c = await _acc.cover(s, cover);
    await _loadSites();
    if (mounted) setState(() => _coverage = c);
  }, done: cover ? tr('{0} profite de l\'abonnement.', [s.name]) : tr('{0} repasse en offre gratuite.', [s.name]));

  /// Entreprise : agents attribués à un site.
  Future<void> _allocate(Site s, SiteCoverage c) async {
    final mine = c.perSite[s.id] ?? 0;
    final n = await showDialog<int>(
      context: context,
      builder: (_) => _AllocateDialog(site: s.name, current: mine, max: mine + c.left),
    );
    if (n == null || n == mine) return;
    await _run(() async {
      final next = await _acc.allocate(s, n);
      await _loadSites();
      if (mounted) setState(() => _coverage = next);
    }, done: n == 0 ? tr('{0} repasse en offre gratuite.', [s.name]) : tr('{0} : {1} agents.', [s.name, n]));
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    return Scaffold(
      appBar: AppBar(title: Text(tr('Mon compte'))),
      body: ListView(
        padding: const EdgeInsets.all(20),
        children: [
          if (!_acc.available)
            _Note(
              icon: Icons.info_outline,
              text: tr('Les comptes arrivent bientôt. En attendant, Vigix fonctionne sans compte, sans limite.'),
            )
          else if (!_acc.signedIn)
            _SignIn(
              busy: _busy,
              onLogin: (e, p) => _run(() => _acc.login(e, p), busy: tr('Connexion et déchiffrement de tes sites…')),
              onRegister: (e, p) => _run(
                () => _acc.register(e, p),
                busy: tr('Création du compte…'),
                done: tr('Compte créé : ton essai de 15 jours commence.'),
              ),
              onForgot: _forgot,
            )
          else
            ..._signedIn(t),
          if (_busy) ...[
            const SizedBox(height: 16),
            const LinearProgressIndicator(),
            if (_busyText != null) ...[const SizedBox(height: 6), Text(_busyText!, style: t.bodySmall)],
          ],
          if (_error != null) ...[
            const SizedBox(height: 12),
            Text(_error!, style: t.bodyMedium?.copyWith(color: Vx.critical)),
          ],
          if (_info != null) ...[const SizedBox(height: 12), Text(_info!, style: t.bodyMedium)],
        ],
      ),
    );
  }

  List<Widget> _signedIn(TextTheme t) {
    final sub = _acc.subscription;
    final sites = widget.store.sites.where((s) => !s.demo).toList();
    final end = sub.periodEnd;
    final (String line, Color color) = switch (sub.status) {
      'trial' => (tr('Essai gratuit : encore {0} jours (jusqu\'au {1}).', [sub.daysLeft(), _date(end!)]), Vx.accent),
      'active' => (tr('Renouvelé automatiquement le {0}.', [_date(end!)]), Vx.ok),
      'canceled' => (tr('Résilié : actif jusqu\'au {0}, puis offre gratuite.', [_date(end!)]), Vx.warning),
      _ => (tr('Offre gratuite : {0} agents par site, avec leurs journaux et leurs alertes.', [freeAgents]), Vx.muted),
    };
    return [
      Text(_acc.email ?? '', style: t.titleLarge),
      const SizedBox(height: 16),
      _Section(
        title: tr('Abonnement'),
        children: [
          Row(
            children: [
              Text(planName(sub.plan), style: t.titleMedium?.copyWith(fontWeight: FontWeight.w700)),
              if (sub.trial) ...[const SizedBox(width: 8), _Chip(tr('Essai'))],
            ],
          ),
          const SizedBox(height: 4),
          Text(line, style: t.bodyMedium?.copyWith(color: color)),
          if (sub.status != 'free') ...[
            const SizedBox(height: 4),
            Row(
              children: [
                Flexible(
                  child: Text(
                    '${sub.agents} agents${sub.trial ? '' : tr(' · {0} / mois', [PlanOffer.euros(sub.monthlyEur)])}',
                    style: t.bodyMedium,
                  ),
                ),
                if (!sub.trial) ...[
                  const SizedBox(width: 4),
                  TextButton(
                    key: const Key('agents-change'),
                    onPressed: _busy ? null : _changeAgents,
                    child: Text(tr('Modifier')),
                  ),
                ],
              ],
            ),
          ],
          const SizedBox(height: 12),
          if (sub.status == 'active' || sub.status == 'canceled')
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                if (sub.status == 'active')
                  OutlinedButton(onPressed: _busy ? null : _cancel, child: Text(tr('Résilier l\'abonnement')))
                else
                  FilledButton(
                    onPressed: _busy ? null : () => _run(_acc.resume, done: tr('Abonnement repris.')),
                    child: Text(tr('Reprendre l\'abonnement')),
                  ),
                if (sub.billing)
                  TextButton.icon(
                    icon: const Icon(Icons.credit_card, size: 18),
                    label: Text(tr('Gérer le paiement')),
                    onPressed: _busy ? null : () => _openStripe(_acc.portalUrl),
                  ),
              ],
            )
          else if (_plans.isEmpty)
            Text(
              tr('Abonnement mensuel, renouvelé automatiquement jusqu\'à résiliation. Le paiement arrive bientôt.'),
              style: t.bodySmall?.copyWith(color: Vx.muted),
            )
          else ...[
            Text(
              sub.trial ? tr('Pour continuer après l\'essai :') : tr('Choisis une offre :'),
              style: t.bodyMedium?.copyWith(color: Vx.muted),
            ),
            const SizedBox(height: 8),
            for (final o in _plans) _PlanTile(offer: o, onPick: _busy ? null : () => _pick(o)),
            const SizedBox(height: 4),
            Text(
              tr(
                'On compte les agents installés : les appareils surveillés sans agent (ping, carte, VM et conteneurs vus par Proxmox) restent illimités. Paiement par carte avec Stripe, au mois ou à l\'année (2 mois offerts), résiliable à tout moment depuis cet écran. Sans support garanti : documentation et réponse par e-mail quand c\'est possible.',
              ),
              style: t.bodySmall?.copyWith(color: Vx.muted),
            ),
            if (sub.billing)
              Align(
                alignment: Alignment.centerLeft,
                child: TextButton.icon(
                  icon: const Icon(Icons.receipt_outlined, size: 18),
                  label: Text(tr('Factures et carte')),
                  onPressed: _busy ? null : () => _openStripe(_acc.portalUrl),
                ),
              ),
          ],
        ],
      ),
      _Section(
        title: tr('Sites synchronisés'),
        children: [
          Text(
            tr(
              '{0} site{1}, chiffrés avec ton mot de passe : tu les retrouves dans chaque appli connectée à ce compte.',
              [sites.length, sites.length > 1 ? 's' : ''],
            ),
            style: t.bodyMedium,
          ),
          if (_acc.lastSync != null) ...[
            const SizedBox(height: 4),
            Text(
              tr('Dernière synchronisation : {0} à {1}:{2}', [
                _date(_acc.lastSync!),
                _acc.lastSync!.hour.toString().padLeft(2, '0'),
                _acc.lastSync!.minute.toString().padLeft(2, '0'),
              ]),
              style: t.bodySmall?.copyWith(color: Vx.muted),
            ),
          ],
          Align(
            alignment: Alignment.centerRight,
            child: TextButton.icon(
              icon: const Icon(Icons.sync, size: 18),
              label: Text(tr('Synchroniser')),
              onPressed: _busy ? null : () => _run(_acc.sync, done: tr('Sites synchronisés.')),
            ),
          ),
        ],
      ),
      _Section(
        title: tr('Licence sur tes sites'),
        children: [
          if (sites.isEmpty) Text(tr('Aucun site pour l\'instant.'), style: t.bodyMedium),
          if (_coverage case final c? when c.agents > 0)
            Padding(
              padding: const EdgeInsets.only(bottom: 6),
              child: Text(
                c.multiSite
                    ? tr(
                        'Réserve : {0} agents répartis sur {1}. Touche un site pour lui en attribuer ; un site sans agents reste en offre gratuite ({2} agents).',
                        [c.given, c.agents, freeAgents],
                      )
                    : tr(
                        'Ton abonnement couvre 1 site avec {0} agents ; les autres restent en offre gratuite ({1} agents).',
                        [c.agents, freeAgents],
                      ),
                style: t.bodySmall?.copyWith(color: Vx.muted),
              ),
            ),
          for (final s in sites)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 3),
              child: Row(
                children: [
                  Expanded(child: Text(s.name, overflow: TextOverflow.ellipsis)),
                  _siteState(t, _sites[s.id], loaded: _sites.containsKey(s.id)),
                  if (_coverage case final c? when c.agents > 0 && c.perSite.containsKey(s.id))
                    c.multiSite
                        ? TextButton(
                            key: Key('allocate-${s.id}'),
                            onPressed: _busy ? null : () => _allocate(s, c),
                            child: Text(c.covers(s.id) ? '${c.perSite[s.id]} agents' : tr('Attribuer')),
                          )
                        : c.covers(s.id)
                        ? const Padding(
                            padding: EdgeInsets.all(12),
                            child: Icon(Icons.verified, color: Vx.ok, size: 20),
                          )
                        : IconButton(
                            tooltip: tr('Couvrir ce site à la place'),
                            icon: const Icon(Icons.swap_horiz, size: 20),
                            onPressed: _busy ? null : () => _toggleCover(s, true),
                          ),
                ],
              ),
            ),
          const SizedBox(height: 4),
          Text(
            tr('Chaque agent renouvelle seul sa licence chaque jour.'),
            style: t.bodySmall?.copyWith(color: Vx.muted),
          ),
          Align(
            alignment: Alignment.centerRight,
            child: TextButton.icon(
              icon: const Icon(Icons.send_outlined, size: 18),
              label: Text(tr('Transmettre maintenant')),
              onPressed: _busy || sites.isEmpty
                  ? null
                  : () => _run(() async {
                      await _acc.refresh();
                      final errors = await _acc.pushTo(widget.store.sites);
                      await _loadSites();
                      if (errors.isNotEmpty) {
                        throw AccountException(
                          tr('Non transmise à : {0} (injoignable ou agent trop ancien).', [errors.keys.join(', ')]),
                        );
                      }
                    }, done: tr('Licence transmise à tes sites.')),
            ),
          ),
        ],
      ),
      const SizedBox(height: 8),
      ListTile(
        contentPadding: EdgeInsets.zero,
        leading: const Icon(Icons.password),
        title: Text(tr('Changer le mot de passe')),
        onTap: _busy ? null : _changePassword,
      ),
      ListTile(
        contentPadding: EdgeInsets.zero,
        leading: const Icon(Icons.logout),
        title: Text(tr('Se déconnecter')),
        subtitle: Text(tr('Tes sites restent dans l\'appli et sur le compte.')),
        onTap: _busy ? null : () => _run(_acc.signOut),
      ),
      ListTile(
        contentPadding: EdgeInsets.zero,
        leading: const Icon(Icons.delete_outline, color: Vx.critical),
        title: Text(tr('Supprimer mon compte'), style: TextStyle(color: Vx.critical)),
        onTap: _busy ? null : _delete,
      ),
    ];
  }

  Widget _siteState(TextTheme t, SiteLicense? l, {required bool loaded}) {
    final (String text, Color color) = !loaded
        ? ('…', Vx.muted)
        : l == null
        ? (tr('injoignable ou agent ancien'), Vx.muted)
        : switch (l.state) {
            'valid' => ('${planName(l.plan)}${l.trial ? ' (essai)' : ''}', Vx.ok),
            'grace' => (tr('{0} · à renouveler', [planName(l.plan)]), Vx.warning),
            'expired' => (tr('licence échue · Gratuite'), Vx.critical),
            'dev' => (tr('version de développement · tout débloqué'), Vx.accentSoft),
            _ => (tr('sans licence · Gratuite'), Vx.muted),
          };
    return Text(text, style: t.bodySmall?.copyWith(color: color));
  }

  Future<void> _cancel() async {
    final end = _acc.subscription.periodEnd;
    final ok = await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        title: Text(tr('Résilier l\'abonnement ?')),
        content: Text(
          tr(
            'Les prélèvements s\'arrêtent. Ton offre {0} reste active jusqu\'au {1}, puis tes sites passent en offre gratuite.',
            [planName(_acc.subscription.plan), end == null ? '' : _date(end)],
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(c, false), child: Text(tr('Garder'))),
          FilledButton(onPressed: () => Navigator.pop(c, true), child: Text(tr('Résilier'))),
        ],
      ),
    );
    if (ok == true) await _run(_acc.cancel, done: tr('Abonnement résilié.'));
  }

  Future<void> _changePassword() async {
    final r = await showDialog<(String, String)>(context: context, builder: (_) => const _PasswordDialog());
    if (r == null) return;
    await _run(
      () => _acc.changePassword(r.$1, r.$2),
      busy: tr('Rechiffrement de ton coffre…'),
      done: tr('Mot de passe changé.'),
    );
  }

  Future<void> _delete() async {
    final pw = TextEditingController();
    final ok = await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        title: Text(tr('Supprimer ton compte ?')),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(
              tr(
                'Ton abonnement, ta licence et tes sites synchronisés sont supprimés du serveur. Les sites restent dans cette appli.',
              ),
            ),
            const SizedBox(height: 12),
            TextField(
              controller: pw,
              obscureText: true,
              decoration: InputDecoration(labelText: tr('Mot de passe'), border: OutlineInputBorder()),
            ),
          ],
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(c, false), child: Text(tr('Annuler'))),
          FilledButton(
            style: FilledButton.styleFrom(backgroundColor: Vx.critical),
            onPressed: () => Navigator.pop(c, true),
            child: Text(tr('Supprimer')),
          ),
        ],
      ),
    );
    if (ok == true) await _run(() => _acc.deleteAccount(pw.text), done: tr('Compte supprimé.'));
  }

  Future<void> _forgot(String address) async {
    await Navigator.of(context).push(
      MaterialPageRoute(
        builder: (_) => _ResetScreen(account: _acc, email: address),
      ),
    );
  }
}

class _Section extends StatelessWidget {
  final String title;
  final List<Widget> children;
  const _Section({required this.title, required this.children});

  @override
  Widget build(BuildContext context) => Card(
    margin: const EdgeInsets.only(bottom: 12),
    child: Padding(
      padding: const EdgeInsets.all(16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(title, style: Theme.of(context).textTheme.labelLarge?.copyWith(color: Vx.muted)),
          const SizedBox(height: 8),
          ...children,
        ],
      ),
    ),
  );
}

class _Chip extends StatelessWidget {
  final String text;
  const _Chip(this.text);

  @override
  Widget build(BuildContext context) => Container(
    padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
    decoration: BoxDecoration(
      color: Vx.accentBg,
      borderRadius: BorderRadius.circular(20),
      border: Border.all(color: Vx.accentLine),
    ),
    child: Text(text, style: Theme.of(context).textTheme.labelSmall?.copyWith(color: Vx.accentSoft)),
  );
}

class _Note extends StatelessWidget {
  final IconData icon;
  final String text;
  final Color color;
  const _Note({required this.icon, required this.text, this.color = Vx.accent});

  @override
  Widget build(BuildContext context) => Card(
    child: Padding(
      padding: const EdgeInsets.all(16),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(icon, color: color, size: 20),
          const SizedBox(width: 12),
          Expanded(child: Text(text, style: Theme.of(context).textTheme.bodyMedium)),
        ],
      ),
    ),
  );
}

/// Connexion ou création de compte.
class _SignIn extends StatefulWidget {
  final bool busy;
  final Future<bool> Function(String email, String password) onLogin;
  final Future<bool> Function(String email, String password) onRegister;
  final Future<void> Function(String email) onForgot;
  const _SignIn({required this.busy, required this.onLogin, required this.onRegister, required this.onForgot});

  @override
  State<_SignIn> createState() => _SignInState();
}

class _SignInState extends State<_SignIn> {
  final _email = TextEditingController();
  final _pw = TextEditingController();
  final _pw2 = TextEditingController();
  bool _create = false;
  bool _show = false;
  String? _local;

  @override
  void dispose() {
    _email.dispose();
    _pw.dispose();
    _pw2.dispose();
    super.dispose();
  }

  void _submit() {
    setState(() => _local = null);
    if (_create) {
      final bad = AccountService.checkPassword(_pw.text);
      if (bad != null || _pw.text != _pw2.text) {
        setState(() => _local = bad ?? tr('Les deux mots de passe ne correspondent pas.'));
        return;
      }
      widget.onRegister(_email.text, _pw.text);
    } else {
      widget.onLogin(_email.text, _pw.text);
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final busy = widget.busy;
    return AutofillGroup(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          SegmentedButton<bool>(
            segments: [
              ButtonSegment(value: false, label: Text(tr('Se connecter'))),
              ButtonSegment(value: true, label: Text(tr('Créer un compte'))),
            ],
            selected: {_create},
            onSelectionChanged: busy ? null : (v) => setState(() => _create = v.first),
          ),
          const SizedBox(height: 16),
          Text(
            _create
                ? tr(
                    '15 jours d\'essai gratuit de l\'offre Pro (5 agents), sans engagement. Tes sites sont chiffrés avec ton mot de passe : sans lui, personne ne peut les lire, pas même Vigix.',
                  )
                : tr('Retrouve tes sites et ton abonnement sur cet appareil.'),
            style: t.bodyMedium?.copyWith(color: Vx.muted),
          ),
          const SizedBox(height: 16),
          TextField(
            key: const Key('account-email'),
            controller: _email,
            enabled: !busy,
            keyboardType: TextInputType.emailAddress,
            autofillHints: const [AutofillHints.email],
            decoration: InputDecoration(labelText: tr('Adresse e-mail'), border: OutlineInputBorder()),
          ),
          const SizedBox(height: 12),
          TextField(
            key: const Key('account-password'),
            controller: _pw,
            enabled: !busy,
            obscureText: !_show,
            autofillHints: [_create ? AutofillHints.newPassword : AutofillHints.password],
            decoration: InputDecoration(
              labelText: tr('Mot de passe'),
              border: const OutlineInputBorder(),
              helperText: _create ? tr('Au moins {0} caractères.', [minPasswordLength]) : null,
              suffixIcon: IconButton(
                tooltip: _show ? tr('Masquer') : tr('Afficher'),
                icon: Icon(_show ? Icons.visibility_off : Icons.visibility),
                onPressed: () => setState(() => _show = !_show),
              ),
            ),
            onSubmitted: (_) => _create ? null : _submit(),
          ),
          if (_create) ...[
            const SizedBox(height: 12),
            TextField(
              key: const Key('account-password2'),
              controller: _pw2,
              enabled: !busy,
              obscureText: !_show,
              autofillHints: const [AutofillHints.newPassword],
              decoration: InputDecoration(labelText: tr('Confirme le mot de passe'), border: OutlineInputBorder()),
              onSubmitted: (_) => _submit(),
            ),
          ],
          if (_local != null) ...[
            const SizedBox(height: 8),
            Text(_local!, style: t.bodyMedium?.copyWith(color: Vx.critical)),
          ],
          const SizedBox(height: 16),
          FilledButton(
            onPressed: busy ? null : _submit,
            child: Text(_create ? tr('Créer mon compte') : tr('Se connecter')),
          ),
          if (!_create)
            TextButton(
              onPressed: busy ? null : () => widget.onForgot(_email.text),
              child: Text(tr('Mot de passe oublié')),
            ),
        ],
      ),
    );
  }
}

class _PasswordDialog extends StatefulWidget {
  const _PasswordDialog();

  @override
  State<_PasswordDialog> createState() => _PasswordDialogState();
}

class _PasswordDialogState extends State<_PasswordDialog> {
  final _old = TextEditingController();
  final _new = TextEditingController();
  final _new2 = TextEditingController();
  String? _err;

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: Text(tr('Changer le mot de passe')),
    content: Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        for (final (c, l) in [
          (_old, tr('Mot de passe actuel')),
          (_new, tr('Nouveau mot de passe')),
          (_new2, tr('Confirme le nouveau')),
        ]) ...[
          TextField(
            controller: c,
            obscureText: true,
            decoration: InputDecoration(labelText: l, border: const OutlineInputBorder()),
          ),
          const SizedBox(height: 10),
        ],
        if (_err != null) Text(_err!, style: const TextStyle(color: Vx.critical)),
      ],
    ),
    actions: [
      TextButton(onPressed: () => Navigator.pop(context), child: Text(tr('Annuler'))),
      FilledButton(
        onPressed: () {
          final bad = AccountService.checkPassword(_new.text);
          if (bad != null || _new.text != _new2.text) {
            setState(() => _err = bad ?? tr('Les deux mots de passe ne correspondent pas.'));
            return;
          }
          Navigator.pop(context, (_old.text, _new.text));
        },
        child: Text(tr('Changer')),
      ),
    ],
  );
}

/// Mot de passe oublié : code par e-mail, puis nouveau mot de passe.
class _ResetScreen extends StatefulWidget {
  final AccountService account;
  final String email;
  const _ResetScreen({required this.account, required this.email});

  @override
  State<_ResetScreen> createState() => _ResetScreenState();
}

class _ResetScreenState extends State<_ResetScreen> {
  late final _email = TextEditingController(text: widget.email);
  final _code = TextEditingController();
  final _pw = TextEditingController();
  final _pw2 = TextEditingController();
  bool _asked = false;
  String? _testCode;
  ResetTicket? _ticket;
  bool _busy = false;
  String? _error;

  Future<void> _go(Future<void> Function() f) async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await f();
    } catch (e) {
      _error = '$e';
    }
    if (mounted) setState(() => _busy = false);
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final ticket = _ticket;
    return Scaffold(
      appBar: AppBar(title: Text(tr('Mot de passe oublié'))),
      body: ListView(
        padding: const EdgeInsets.all(20),
        children: [
          TextField(
            controller: _email,
            enabled: !_asked && !_busy,
            keyboardType: TextInputType.emailAddress,
            decoration: InputDecoration(labelText: tr('Adresse e-mail'), border: OutlineInputBorder()),
          ),
          const SizedBox(height: 12),
          if (!_asked)
            FilledButton(
              onPressed: _busy
                  ? null
                  : () => _go(() async {
                      final r = await widget.account.requestReset(_email.text);
                      _asked = true;
                      _testCode = r.testCode;
                    }),
              child: Text(tr('Recevoir un code')),
            )
          else if (ticket == null) ...[
            if (_testCode != null)
              _Note(
                icon: Icons.science_outlined,
                color: Vx.warning,
                text: tr('Mode test : l\'envoi d\'e-mails n\'est pas encore en place. Ton code est {0}.', [_testCode]),
              )
            else
              Text(
                tr('Si un compte existe pour cette adresse, un code vient d\'y être envoyé (valable 15 minutes).'),
                style: t.bodyMedium,
              ),
            const SizedBox(height: 12),
            TextField(
              key: const Key('reset-code'),
              controller: _code,
              keyboardType: TextInputType.number,
              maxLength: 6,
              inputFormatters: [FilteringTextInputFormatter.digitsOnly],
              decoration: InputDecoration(labelText: tr('Code à 6 chiffres'), border: OutlineInputBorder()),
            ),
            FilledButton(
              onPressed: _busy
                  ? null
                  : () => _go(() async {
                      _ticket = await widget.account.verifyReset(_email.text, _code.text);
                    }),
              child: Text(tr('Valider le code')),
            ),
          ] else ...[
            if (ticket.keepsSites)
              _Note(
                icon: Icons.verified_outlined,
                color: Vx.ok,
                text: tr(
                  'Adresse vérifiée. Tes sites et ton abonnement sont conservés : choisis un nouveau mot de passe.',
                ),
              )
            else
              _Note(
                icon: Icons.warning_amber_rounded,
                color: Vx.warning,
                text: tr(
                  'Tes sites synchronisés ne peuvent pas être récupérés ici (mode test sans envoi d\'e-mails, ou compte sans copie de récupération). Ceux présents dans cette appli seront renvoyés sur le compte ; les autres seront à rajouter. Ton abonnement est conservé.',
                ),
              ),
            const SizedBox(height: 12),
            TextField(
              key: const Key('reset-pw'),
              controller: _pw,
              obscureText: true,
              decoration: InputDecoration(labelText: tr('Nouveau mot de passe'), border: OutlineInputBorder()),
            ),
            const SizedBox(height: 12),
            TextField(
              key: const Key('reset-pw2'),
              controller: _pw2,
              obscureText: true,
              decoration: InputDecoration(labelText: tr('Confirme le mot de passe'), border: OutlineInputBorder()),
            ),
            const SizedBox(height: 12),
            FilledButton(
              onPressed: _busy
                  ? null
                  : () => _go(() async {
                      if (_pw.text != _pw2.text) {
                        throw AccountException(tr('Les deux mots de passe ne correspondent pas.'));
                      }
                      await widget.account.finishReset(_email.text, ticket, _pw.text);
                      if (context.mounted) Navigator.of(context).pop();
                    }),
              child: Text(tr('Changer le mot de passe')),
            ),
          ],
          if (_busy) ...[const SizedBox(height: 16), const LinearProgressIndicator()],
          if (_error != null) ...[
            const SizedBox(height: 12),
            Text(_error!, style: t.bodyMedium?.copyWith(color: Vx.critical)),
          ],
        ],
      ),
    );
  }
}

class _PlanTile extends StatelessWidget {
  final PlanOffer offer;
  final VoidCallback? onPick;
  const _PlanTile({required this.offer, required this.onPick});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final best = offer.plan == 'pro';
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.fromLTRB(14, 12, 10, 12),
      decoration: BoxDecoration(
        color: best ? Vx.accentBg : Vx.raised,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: best ? Vx.accentLine : Vx.border),
      ),
      child: Row(
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Wrap(
                  spacing: 8,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    Text(planName(offer.plan), style: t.titleSmall?.copyWith(fontWeight: FontWeight.w700)),
                    Text(offer.price, style: t.bodySmall?.copyWith(color: Vx.accentSoft)),
                  ],
                ),
                const SizedBox(height: 4),
                Text(offer.description, style: t.bodySmall?.copyWith(color: Vx.muted, height: 1.35)),
              ],
            ),
          ),
          const SizedBox(width: 8),
          best
              ? FilledButton(onPressed: onPick, child: Text(tr('Choisir')))
              : FilledButton.tonal(onPressed: onPick, child: Text(tr('Choisir'))),
        ],
      ),
    );
  }
}

/// Nombre d'agents (et à l'achat : mois ou année), avec le prix qui en découle.
class _AgentsDialog extends StatefulWidget {
  final PlanOffer offer;
  final int initial;
  final bool choosePeriod;
  const _AgentsDialog({required this.offer, required this.initial, this.choosePeriod = false});

  @override
  State<_AgentsDialog> createState() => _AgentsDialogState();
}

class _AgentsDialogState extends State<_AgentsDialog> {
  late int _n = widget.initial.clamp(widget.offer.included, widget.offer.maxAgents);
  bool _year = false;

  void _add(int d) => setState(() => _n = (_n + d).clamp(widget.offer.included, widget.offer.maxAgents));

  @override
  Widget build(BuildContext context) {
    final o = widget.offer;
    final t = Theme.of(context).textTheme;
    final total = o.total(_n, year: _year);
    return AlertDialog(
      title: Text(tr('{0} : nombre d\'agents', [planName(o.plan)])),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              IconButton(
                key: const Key('agents-minus10'),
                onPressed: _n > o.included ? () => _add(-10) : null,
                icon: const Icon(Icons.keyboard_double_arrow_left),
              ),
              IconButton.filledTonal(
                key: const Key('agents-minus'),
                onPressed: _n > o.included ? () => _add(-1) : null,
                icon: const Icon(Icons.remove),
              ),
              SizedBox(
                width: 64,
                child: Text(
                  '$_n',
                  key: const Key('agents-count'),
                  textAlign: TextAlign.center,
                  style: t.headlineMedium,
                ),
              ),
              IconButton.filledTonal(
                key: const Key('agents-plus'),
                onPressed: _n < o.maxAgents ? () => _add(1) : null,
                icon: const Icon(Icons.add),
              ),
              IconButton(
                key: const Key('agents-plus10'),
                onPressed: _n < o.maxAgents ? () => _add(10) : null,
                icon: const Icon(Icons.keyboard_double_arrow_right),
              ),
            ],
          ),
          if (widget.choosePeriod && o.availableYear) ...[
            const SizedBox(height: 12),
            SegmentedButton<bool>(
              segments: [
                ButtonSegment(value: false, label: Text(tr('Au mois'))),
                ButtonSegment(value: true, label: Text(tr('À l\'année'))),
              ],
              selected: {_year},
              onSelectionChanged: (v) => setState(() => _year = v.first),
            ),
          ],
          const SizedBox(height: 12),
          Text(
            _year ? tr('{0} par an', [PlanOffer.euros(total)]) : tr('{0} par mois', [PlanOffer.euros(total)]),
            key: const Key('agents-total'),
            style: t.titleMedium?.copyWith(color: Vx.accentSoft),
          ),
          const SizedBox(height: 4),
          Text(
            tr(
              '{0} agents compris, puis {1} par agent et par mois{2}. Un changement en cours de période est facturé au prorata.',
              [o.included, PlanOffer.euros(o.extraEur), _year ? tr(' ; à l\'année, 2 mois offerts') : ''],
            ),
            textAlign: TextAlign.center,
            style: const TextStyle(color: Vx.muted, fontSize: 12),
          ),
        ],
      ),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context), child: Text(tr('Annuler'))),
        FilledButton(onPressed: () => Navigator.pop(context, (_n, _year)), child: Text(tr('Valider'))),
      ],
    );
  }
}

/// Entreprise : agents de la réserve attribués à un site.
class _AllocateDialog extends StatefulWidget {
  final String site;
  final int current;
  final int max;
  const _AllocateDialog({required this.site, required this.current, required this.max});

  @override
  State<_AllocateDialog> createState() => _AllocateDialogState();
}

class _AllocateDialogState extends State<_AllocateDialog> {
  late int _n = widget.current;

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: Text(widget.site),
    content: Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        Row(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            IconButton.filledTonal(
              key: const Key('alloc-minus'),
              onPressed: _n > 0 ? () => setState(() => _n--) : null,
              icon: const Icon(Icons.remove),
            ),
            SizedBox(
              width: 64,
              child: Text(
                '$_n',
                key: const Key('alloc-count'),
                textAlign: TextAlign.center,
                style: Theme.of(context).textTheme.headlineMedium,
              ),
            ),
            IconButton.filledTonal(
              key: const Key('alloc-plus'),
              onPressed: _n < widget.max ? () => setState(() => _n++) : null,
              icon: const Icon(Icons.add),
            ),
          ],
        ),
        const SizedBox(height: 8),
        Text(
          _n == 0
              ? tr('Ce site repasse en offre gratuite ({0} agents).', [freeAgents])
              : tr('{0} agents resteront dans la réserve.', [widget.max - _n]),
          textAlign: TextAlign.center,
          style: const TextStyle(color: Vx.muted, fontSize: 12),
        ),
      ],
    ),
    actions: [
      TextButton(onPressed: () => Navigator.pop(context), child: Text(tr('Annuler'))),
      FilledButton(onPressed: () => Navigator.pop(context, _n), child: Text(tr('Valider'))),
    ],
  );
}
