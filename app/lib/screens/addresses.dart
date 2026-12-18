import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';
import '../store.dart';
import '../i18n.dart';

/// Adresses de connexion d'un site : la principale (réseau local) et des
/// adresses de secours, par exemple celle du hub sur le VPN (NetBird, Tailscale).
class AddressesScreen extends StatefulWidget {
  final SiteStore store;
  final Site site;
  const AddressesScreen({super.key, required this.store, required this.site});

  @override
  State<AddressesScreen> createState() => _AddressesScreenState();
}

class _AddressesScreenState extends State<AddressesScreen> {
  late List<String> _alts = [...widget.site.altUrls];
  final _ctrl = TextEditingController();
  String? _error;
  bool _testing = false;

  Future<void> _add() async {
    var url = _ctrl.text.trim();
    if (url.isEmpty) return;
    if (!url.startsWith('https://')) url = 'https://$url';
    final uri = Uri.tryParse(url);
    if (uri == null || uri.host.isEmpty) {
      setState(() => _error = tr('Adresse invalide.'));
      return;
    }
    if (!uri.hasPort) url = '$url:9100';
    if (url == widget.site.url || _alts.contains(url)) {
      setState(() => _error = tr('Cette adresse est déjà enregistrée.'));
      return;
    }
    // Vérifie que c'est bien le même hub (même certificat) avant d'enregistrer.
    setState(() {
      _testing = true;
      _error = null;
    });
    final probe = Site(id: 'probe', name: '', url: url, token: widget.site.token, fingerprint: widget.site.fingerprint);
    String? warning;
    try {
      await VigixApi(probe).status();
    } on VigixException catch (e) {
      if (!e.unreachable) {
        setState(() {
          _testing = false;
          _error = e.message;
        });
        return;
      }
      warning = tr('Adresse enregistrée, mais injoignable pour l\'instant (VPN coupé ?).');
    }
    _alts = [..._alts, url];
    await widget.store.setAltUrls(widget.site, _alts);
    _ctrl.clear();
    if (!mounted) return;
    setState(() => _testing = false);
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(warning ?? tr('Adresse ajoutée et vérifiée.'))));
  }

  Future<void> _remove(String url) async {
    setState(() => _alts = _alts.where((u) => u != url).toList());
    await widget.store.setAltUrls(widget.site, _alts);
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final active = VigixApi.activeUrl(widget.site);
    Widget tile(String url, {required bool primary}) => ListTile(
      leading: Icon(primary ? Icons.home_outlined : Icons.vpn_lock_outlined),
      title: Text(Uri.parse(url).authority),
      subtitle: Text(
        [primary ? tr('Principale') : tr('Secours'), if (url == active) tr('utilisée en ce moment')].join(' · '),
      ),
      trailing: primary
          ? null
          : IconButton(tooltip: tr('Retirer'), icon: const Icon(Icons.delete_outline), onPressed: () => _remove(url)),
    );
    return Scaffold(
      appBar: AppBar(title: Text(tr('Adresses de connexion'))),
      body: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          Text(
            tr(
              'L\'appli essaie la dernière adresse qui a fonctionné, puis les autres. Hors de chez toi, elle se relie directement au hub, sans VPN ni port ouvert.',
            ),
            style: t.bodyMedium,
          ),
          const SizedBox(height: 16),
          Card(
            child: Column(
              children: [
                tile(widget.site.url, primary: true),
                for (final u in _alts) tile(u, primary: false),
                if (widget.site.hasPush)
                  ListTile(
                    leading: const Icon(Icons.public),
                    title: Text(tr('Connexion directe à distance')),
                    subtitle: Text(
                      [
                        tr('Automatique hors du réseau local'),
                        if (active == VigixApi.p2p) tr('utilisée en ce moment'),
                      ].join(' · '),
                    ),
                  ),
              ],
            ),
          ),
          const SizedBox(height: 24),
          Text(tr('Ajouter une adresse de secours'), style: t.titleSmall),
          const SizedBox(height: 8),
          TextField(
            controller: _ctrl,
            enabled: !_testing,
            decoration: InputDecoration(
              labelText: tr('Ex. 100.64.0.12:9100'),
              border: const OutlineInputBorder(),
              errorText: _error,
              errorMaxLines: 3,
            ),
            onSubmitted: (_) => _add(),
          ),
          const SizedBox(height: 12),
          FilledButton(
            onPressed: _testing ? null : _add,
            child: _testing
                ? const SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2))
                : Text(tr('Vérifier et ajouter')),
          ),
          const SizedBox(height: 16),
          Text(
            tr(
              'Le certificat du hub est vérifié sur chaque adresse : une adresse qui mène à une autre machine est refusée. La connexion directe est chiffrée de bout en bout ; si elle échoue (certains réseaux 4G/5G très fermés), ajoute ici une adresse VPN.',
            ),
            style: t.bodySmall,
          ),
        ],
      ),
    );
  }
}
