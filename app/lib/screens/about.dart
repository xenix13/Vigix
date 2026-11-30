import 'package:material_ui/material_ui.dart';

import '../theme/palette.dart';
import '../update/releases.dart';
import '../widgets/logo.dart';

/// À propos : version de l'appli et mise à jour (Android).
class AboutScreen extends StatefulWidget {
  const AboutScreen({super.key});

  @override
  State<AboutScreen> createState() => _AboutScreenState();
}

class _AboutScreenState extends State<AboutScreen> {
  String? _current;
  ReleaseInfo? _latest;
  Object? _error;
  bool _checking = true;
  int? _progress;
  String? _step;

  @override
  void initState() {
    super.initState();
    _check();
  }

  Future<void> _check() async {
    setState(() {
      _checking = true;
      _error = null;
    });
    try {
      final cur = await appVersion();
      final rel = await latestRelease();
      if (!mounted) return;
      setState(() {
        _current = cur;
        _latest = rel;
      });
    } catch (e) {
      if (mounted) setState(() => _error = e);
    } finally {
      if (mounted) setState(() => _checking = false);
    }
  }

  Future<void> _install() async {
    setState(() {
      _error = null;
      _step = 'Préparation…';
    });
    try {
      await for (final (p, msg) in AppUpdater.install(_latest!)) {
        if (!mounted) return;
        setState(() {
          _progress = p;
          _step = msg;
        });
      }
    } catch (e) {
      if (mounted) {
        setState(() {
          _error = e;
          _step = null;
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final cur = _current, rel = _latest;
    final newer = cur != null && rel != null && compareVersions(cur, rel.version) < 0;
    return Scaffold(
      appBar: AppBar(title: const Text('À propos et mises à jour')),
      body: ListView(
        padding: const EdgeInsets.all(20),
        children: [
          const Center(child: VigixIcon(size: 88)),
          const SizedBox(height: 14),
          Center(
            child: Text('Vigix', style: t.headlineSmall?.copyWith(fontWeight: FontWeight.w700)),
          ),
          Center(
            child: Text(cur == null ? '' : 'Version $cur', style: t.bodyMedium?.copyWith(color: Vx.muted)),
          ),
          const SizedBox(height: 24),
          Card(
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text('Mise à jour de l\'appli', style: t.titleMedium),
                  const SizedBox(height: 8),
                  if (_checking)
                    const LinearProgressIndicator()
                  else if (rel != null && !newer)
                    Text('Tu as la dernière version (${rel.version}).', style: t.bodyMedium)
                  else if (rel != null) ...[
                    Text('Version ${rel.version} disponible.', style: t.bodyMedium),
                    const SizedBox(height: 12),
                    if (_step != null) ...[
                      LinearProgressIndicator(value: _progress == null ? null : _progress! / 100),
                      const SizedBox(height: 6),
                      Text(_step!, style: t.bodySmall),
                    ] else if (AppUpdater.supported)
                      FilledButton.icon(
                        icon: const Icon(Icons.system_update),
                        label: Text('Installer la version ${rel.version}'),
                        onPressed: _install,
                      )
                    else
                      Text('Télécharge-la depuis la page des versions : ${rel.url}', style: t.bodySmall),
                  ],
                  if (_error != null) ...[
                    const SizedBox(height: 10),
                    Text('$_error'.replaceFirst('Bad state: ', ''), style: t.bodySmall?.copyWith(color: Vx.critical)),
                  ],
                  const SizedBox(height: 8),
                  Align(
                    alignment: Alignment.centerRight,
                    child: TextButton(onPressed: _checking ? null : _check, child: const Text('Vérifier')),
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 12),
          Text(
            'Chaque version est signée : l\'appli vérifie la signature et l\'empreinte du fichier avant de l\'installer. '
            'Les agents se mettent à jour depuis l\'onglet Pile.',
            style: t.bodySmall?.copyWith(color: Vx.muted),
          ),
        ],
      ),
    );
  }
}
