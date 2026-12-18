import 'package:flutter/foundation.dart';
import 'package:material_ui/material_ui.dart';
import 'package:mobile_scanner/mobile_scanner.dart';

import '../api.dart';
import '../models.dart';
import '../i18n.dart';

/// Ajout d'un site : scan du QR code de « vigix pair », ou saisie manuelle.
/// La connexion est testée avant l'enregistrement.
class AddSiteScreen extends StatefulWidget {
  const AddSiteScreen({super.key});

  @override
  State<AddSiteScreen> createState() => _AddSiteScreenState();
}

bool get canScan =>
    !kIsWeb && (defaultTargetPlatform == TargetPlatform.android || defaultTargetPlatform == TargetPlatform.iOS);

class _AddSiteScreenState extends State<AddSiteScreen> {
  final _url = TextEditingController();
  final _token = TextEditingController();
  final _fp = TextEditingController();
  final _name = TextEditingController();
  final _code = TextEditingController();
  bool _scanning = canScan;
  bool _busy = false;
  String? _error;

  Future<void> _connect(Site site) async {
    setState(() {
      _busy = true;
      _error = null;
      _scanning = false;
    });
    try {
      final status = await VigixApi(site).status();
      final named = site.name == Uri.parse(site.url).host && status.site.isNotEmpty
          ? site.copyWith(name: status.site)
          : site;
      if (mounted) Navigator.of(context).pop(named);
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _busy = false;
        _error = '$e';
      });
    }
  }

  void _fromCode(String raw) {
    final site = Site.fromPairingCode(raw);
    if (site == null) {
      setState(() => _error = tr('Ce code n\'est pas un code d\'appairage Vigix.'));
      return;
    }
    _connect(site);
  }

  void _manual() {
    var url = _url.text.trim();
    if (!url.startsWith('https://')) url = 'https://$url';
    if (!RegExp(r':\d+$').hasMatch(Uri.parse(url).authority)) url = '$url:9100';
    final fp = normalizeFingerprint(_fp.text);
    if (_token.text.trim().length < 24 || fp.length != 95) {
      setState(
        () => _error = tr('Vérifie le jeton (24 caractères minimum) et l\'empreinte (64 caractères hexadécimaux).'),
      );
      return;
    }
    _connect(
      Site(
        id: DateTime.now().microsecondsSinceEpoch.toString(),
        name: _name.text.trim().isEmpty ? Uri.parse(url).host : _name.text.trim(),
        url: url,
        token: _token.text.trim(),
        fingerprint: fp,
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    return Scaffold(
      appBar: AppBar(title: Text(tr('Connecter un site'))),
      body: _busy
          ? Center(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  CircularProgressIndicator(),
                  SizedBox(height: 16),
                  Text(tr('Connexion et vérification du certificat…')),
                ],
              ),
            )
          : ListView(
              padding: const EdgeInsets.all(16),
              children: [
                if (_error != null)
                  Card(
                    color: Theme.of(context).colorScheme.errorContainer,
                    child: ListTile(leading: const Icon(Icons.error_outline), title: Text(_error!)),
                  ),
                if (_scanning) ...[
                  Text(tr('Sur le hub, lance « vigix pair » et scanne le QR code affiché.'), style: t.bodyLarge),
                  const SizedBox(height: 12),
                  ClipRRect(
                    borderRadius: BorderRadius.circular(16),
                    child: SizedBox(
                      height: 320,
                      child: MobileScanner(
                        onDetect: (capture) {
                          final raw = capture.barcodes.firstOrNull?.rawValue;
                          if (raw != null && _scanning) _fromCode(raw);
                        },
                      ),
                    ),
                  ),
                  TextButton(
                    onPressed: () => setState(() => _scanning = false),
                    child: Text(tr('Saisir les informations à la main')),
                  ),
                ] else ...[
                  Text(
                    tr('Sur le hub, « vigix pair » affiche un code d\'appairage. Colle-le ici :'),
                    style: t.bodyLarge,
                  ),
                  const SizedBox(height: 12),
                  TextField(
                    controller: _code,
                    decoration: InputDecoration(
                      labelText: tr('Code d\'appairage (vigix://pair?…)'),
                      border: OutlineInputBorder(),
                    ),
                  ),
                  const SizedBox(height: 8),
                  Align(
                    alignment: Alignment.centerRight,
                    child: FilledButton(onPressed: () => _fromCode(_code.text), child: Text(tr('Connecter'))),
                  ),
                  const Divider(height: 40),
                  Text(tr('Ou saisis chaque information (affichées par « vigix api ») :'), style: t.bodyMedium),
                  const SizedBox(height: 12),
                  TextField(
                    controller: _url,
                    decoration: InputDecoration(
                      labelText: tr('Adresse (ex. 192.168.1.10:9100)'),
                      border: OutlineInputBorder(),
                    ),
                  ),
                  const SizedBox(height: 12),
                  TextField(
                    controller: _token,
                    decoration: InputDecoration(labelText: tr('Jeton'), border: OutlineInputBorder()),
                  ),
                  const SizedBox(height: 12),
                  TextField(
                    controller: _fp,
                    decoration: InputDecoration(labelText: tr('Empreinte du certificat'), border: OutlineInputBorder()),
                  ),
                  const SizedBox(height: 12),
                  TextField(
                    controller: _name,
                    decoration: InputDecoration(
                      labelText: tr('Nom du site (facultatif)'),
                      border: OutlineInputBorder(),
                    ),
                  ),
                  const SizedBox(height: 16),
                  FilledButton(
                    onPressed: _manual,
                    style: FilledButton.styleFrom(minimumSize: const Size.fromHeight(48)),
                    child: Text(tr('Connecter')),
                  ),
                  if (canScan)
                    TextButton(
                      onPressed: () => setState(() => _scanning = true),
                      child: Text(tr('Scanner un QR code')),
                    ),
                ],
              ],
            ),
    );
  }
}
