import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../account/account.dart';
import '../api.dart';
import '../models.dart';
import '../store.dart';
import '../theme/palette.dart';

/// « Mon compte » : connexion par code e-mail et licence des sites.
class AccountScreen extends StatefulWidget {
  final AccountService account;
  final SiteStore store;
  const AccountScreen({super.key, required this.account, required this.store});

  @override
  State<AccountScreen> createState() => _AccountScreenState();
}

class _AccountScreenState extends State<AccountScreen> {
  final _email = TextEditingController();
  final _code = TextEditingController();
  bool _codeAsked = false;
  String? _testCode;
  bool _busy = false;
  String? _error;
  String? _info;
  Map<String, SiteLicense?> _sites = {};

  AccountService get _acc => widget.account;

  @override
  void initState() {
    super.initState();
    _acc.addListener(_changed);
    if (_acc.signedIn) _loadSites();
  }

  @override
  void dispose() {
    _acc.removeListener(_changed);
    _email.dispose();
    _code.dispose();
    super.dispose();
  }

  void _changed() {
    if (mounted) setState(() {});
  }

  Future<void> _run(Future<void> Function() f) async {
    setState(() {
      _busy = true;
      _error = null;
      _info = null;
    });
    try {
      await f();
    } catch (e) {
      _error = '$e';
    }
    if (mounted) setState(() => _busy = false);
  }

  Future<void> _ask() => _run(() async {
    final r = await _acc.requestCode(_email.text);
    _codeAsked = true;
    _testCode = r.testCode;
    _code.clear();
  });

  Future<void> _verify() => _run(() async {
    await _acc.verify(_email.text, _code.text);
    _codeAsked = false;
    _testCode = null;
    await _push();
  });

  Future<void> _push() async {
    final errors = await _acc.pushTo(widget.store.sites);
    await _loadSites();
    _info = errors.isEmpty
        ? 'Licence transmise à tes sites.'
        : 'Licence non transmise à : ${errors.keys.join(', ')} (injoignable ou agent trop ancien).';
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
    if (mounted) setState(() => _sites = out);
  }

  String _date(DateTime d) => '${d.day.toString().padLeft(2, '0')}/${d.month.toString().padLeft(2, '0')}/${d.year}';

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    return Scaffold(
      appBar: AppBar(title: const Text('Mon compte')),
      body: ListView(
        padding: const EdgeInsets.all(20),
        children: [
          if (!_acc.available)
            _note(
              t,
              Icons.info_outline,
              'Les comptes arrivent bientôt. En attendant, Vigix fonctionne sans compte, sans limite.',
            )
          else if (!_acc.signedIn)
            ..._signIn(t)
          else
            ..._signedIn(t),
          if (_busy) ...[const SizedBox(height: 16), const LinearProgressIndicator()],
          if (_error != null) ...[
            const SizedBox(height: 12),
            Text(_error!, style: t.bodyMedium?.copyWith(color: Vx.critical)),
          ],
          if (_info != null) ...[const SizedBox(height: 12), Text(_info!, style: t.bodyMedium)],
        ],
      ),
    );
  }

  Widget _note(TextTheme t, IconData icon, String text, {Color color = Vx.accent}) => Card(
    child: Padding(
      padding: const EdgeInsets.all(16),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(icon, color: color, size: 20),
          const SizedBox(width: 12),
          Expanded(child: Text(text, style: t.bodyMedium)),
        ],
      ),
    ),
  );

  List<Widget> _signIn(TextTheme t) => [
    Text('Connexion', style: t.titleLarge),
    const SizedBox(height: 6),
    Text(
      'Pas de mot de passe : tu reçois un code par e-mail. Le compte porte ton abonnement et sa licence, '
      'que l\'appli transmet à tes sites.',
      style: t.bodyMedium?.copyWith(color: Vx.muted),
    ),
    const SizedBox(height: 20),
    TextField(
      key: const Key('account-email'),
      controller: _email,
      enabled: !_codeAsked && !_busy,
      keyboardType: TextInputType.emailAddress,
      autofillHints: const [AutofillHints.email],
      decoration: const InputDecoration(labelText: 'Adresse e-mail', border: OutlineInputBorder()),
      onSubmitted: (_) => _ask(),
    ),
    const SizedBox(height: 12),
    if (!_codeAsked)
      FilledButton(onPressed: _busy ? null : _ask, child: const Text('Recevoir un code'))
    else ...[
      if (_testCode != null)
        _note(
          t,
          Icons.science_outlined,
          'Mode test : l\'envoi d\'e-mails n\'est pas encore en place. Ton code est $_testCode.',
          color: Vx.warning,
        )
      else
        Text('Code envoyé à ${_email.text.trim()}. Il est valable 10 minutes.', style: t.bodyMedium),
      const SizedBox(height: 12),
      TextField(
        key: const Key('account-code'),
        controller: _code,
        enabled: !_busy,
        keyboardType: TextInputType.number,
        maxLength: 6,
        inputFormatters: [FilteringTextInputFormatter.digitsOnly],
        autofillHints: const [AutofillHints.oneTimeCode],
        decoration: const InputDecoration(labelText: 'Code à 6 chiffres', border: OutlineInputBorder()),
        onSubmitted: (_) => _verify(),
      ),
      FilledButton(onPressed: _busy ? null : _verify, child: const Text('Se connecter')),
      TextButton(
        onPressed: _busy ? null : () => setState(() => _codeAsked = false),
        child: const Text('Changer d\'adresse'),
      ),
    ],
  ];

  List<Widget> _signedIn(TextTheme t) {
    final l = _acc.license;
    final sites = widget.store.sites.where((s) => !s.demo).toList();
    return [
      Card(
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(_acc.email ?? '', style: t.titleMedium),
              const SizedBox(height: 10),
              Row(
                children: [
                  Text('Offre ', style: t.bodyMedium?.copyWith(color: Vx.muted)),
                  Text(planName(l?.plan ?? 'free'), style: t.bodyMedium?.copyWith(fontWeight: FontWeight.w600)),
                ],
              ),
              if (l != null) ...[
                const SizedBox(height: 4),
                Text(
                  l.plan == 'free'
                      ? 'Niveau gratuit : jusqu\'à ${l.maxHosts} hôtes.'
                      : 'Licence valable jusqu\'au ${_date(l.expires)}, renouvelée à chaque ouverture de l\'appli.',
                  style: t.bodySmall?.copyWith(color: Vx.muted),
                ),
              ],
            ],
          ),
        ),
      ),
      const SizedBox(height: 12),
      Card(
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text('Licence sur tes sites', style: t.titleMedium),
              const SizedBox(height: 8),
              if (sites.isEmpty) Text('Aucun site pour l\'instant.', style: t.bodyMedium),
              for (final s in sites)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 3),
                  child: Row(
                    children: [
                      Expanded(child: Text(s.name, overflow: TextOverflow.ellipsis)),
                      _siteState(t, _sites[s.id], loaded: _sites.containsKey(s.id)),
                    ],
                  ),
                ),
              const SizedBox(height: 8),
              Align(
                alignment: Alignment.centerRight,
                child: OutlinedButton.icon(
                  icon: const Icon(Icons.sync, size: 18),
                  label: const Text('Renouveler et transmettre'),
                  onPressed: _busy || sites.isEmpty
                      ? null
                      : () => _run(() async {
                          await _acc.refresh();
                          await _push();
                        }),
                ),
              ),
            ],
          ),
        ),
      ),
      const SizedBox(height: 12),
      TextButton.icon(
        icon: const Icon(Icons.logout, size: 18),
        label: const Text('Se déconnecter'),
        onPressed: _busy ? null : () => _run(_acc.signOut),
      ),
      Text(
        'Tes sites gardent leur licence jusqu\'à son échéance, puis 14 jours de grâce.',
        style: t.bodySmall?.copyWith(color: Vx.muted),
      ),
    ];
  }

  Widget _siteState(TextTheme t, SiteLicense? l, {required bool loaded}) {
    final (String text, Color color) = !loaded
        ? ('…', Vx.muted)
        : l == null
        ? ('injoignable ou agent ancien', Vx.muted)
        : switch (l.state) {
            'valid' => (planName(l.plan), Vx.ok),
            'grace' => ('${planName(l.plan)} · à renouveler', Vx.warning),
            'expired' => ('licence échue · Gratuite', Vx.critical),
            _ => ('sans licence · Gratuite', Vx.muted),
          };
    return Text(text, style: t.bodySmall?.copyWith(color: color));
  }
}
