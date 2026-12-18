import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';

import '../theme/palette.dart';
import '../update/releases.dart';
import '../widgets/logo.dart';
import '../i18n.dart';

/// Mises à jour : l'appli (Android) et les agents du site, ensemble ou séparément.
class AboutScreen extends StatefulWidget {
  final VigixApi? api; // site courant : ses agents sont proposés aussi
  const AboutScreen({super.key, this.api});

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
  AgentUpdates? _agents;
  String? _agentStep;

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
      AgentUpdates? ag;
      try {
        ag = await widget.api?.updates(refresh: true);
      } catch (_) {
        ag = null; // hub injoignable : seule l'appli est proposée
      }
      if (!mounted) return;
      setState(() {
        _current = cur;
        _latest = rel;
        _agents = ag;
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
      _step = tr('Préparation…');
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

  bool get _agentsOutdated => _agents != null && _agents!.available && _agents!.canUpdate;
  bool get _appOutdated =>
      AppUpdater.supported && _current != null && _latest != null && compareVersions(_current!, _latest!.version) < 0;

  /// Les agents d'abord (secours puis maître), puis l'appli.
  Future<void> _updateAll() async {
    final api = widget.api;
    if (_agentsOutdated && api != null) {
      setState(() {
        _error = null;
        _agentStep = tr('Mise à jour des agents…');
      });
      try {
        await api.startUpdate();
        final until = DateTime.now().add(const Duration(minutes: 20));
        while (mounted && DateTime.now().isBefore(until)) {
          await Future<void>.delayed(const Duration(seconds: 4));
          AgentUpdates? up;
          try {
            up = await api.updates();
          } catch (_) {
            continue; // le maître redémarre : un secours répond au passage suivant
          }
          if (!mounted || up == null) break;
          final done = up.steps.where((x) => x.state == 'done').length;
          setState(() {
            _agents = up;
            _agentStep = up!.running ? tr('Agents : {0} / {1} à jour…', [done, up.steps.length]) : null;
          });
          if (!up.running) break;
        }
      } catch (e) {
        if (mounted) setState(() => _error = e);
        return;
      }
      if (mounted) setState(() => _agentStep = null);
    }
    if (_appOutdated && mounted) await _install();
  }

  Widget _agentsCard(TextTheme t) {
    final a = _agents!;
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(tr('Agents du site'), style: t.titleMedium),
            const SizedBox(height: 8),
            for (final x in a.agents)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 2),
                child: Row(
                  children: [
                    Expanded(child: Text(x.host)),
                    Text(
                      x.online ? x.version : tr('hors ligne'),
                      style: t.bodySmall?.copyWith(
                        color: x.online && a.latest != null && compareVersions(x.version, a.latest!) < 0
                            ? Vx.warning
                            : Vx.muted,
                      ),
                    ),
                  ],
                ),
              ),
            if (_agentStep != null) ...[
              const SizedBox(height: 8),
              const LinearProgressIndicator(),
              const SizedBox(height: 6),
              Text(_agentStep!, style: t.bodySmall),
            ] else if (a.available && !a.canUpdate)
              Padding(
                padding: const EdgeInsets.only(top: 6),
                child: Text(tr('La mise à jour des agents se lance quand le hub est maître.'), style: t.bodySmall),
              ),
          ],
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final cur = _current, rel = _latest;
    final newer = cur != null && rel != null && compareVersions(cur, rel.version) < 0;
    return Scaffold(
      appBar: AppBar(title: Text(tr('Mises à jour'))),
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
          if (!_checking && (_agentsOutdated || _appOutdated) && _step == null && _agentStep == null) ...[
            FilledButton.icon(
              icon: const Icon(Icons.system_update_alt),
              label: Text(
                _agentsOutdated && _appOutdated
                    ? tr('Tout mettre à jour en {0}', [_latest!.version])
                    : tr('Mettre à jour en {0}', [_latest!.version]),
              ),
              onPressed: _updateAll,
            ),
            const SizedBox(height: 6),
            Text(
              _agentsOutdated && _appOutdated
                  ? tr('Les agents d\'abord (secours puis maître), puis l\'appli : Android te demandera de confirmer.')
                  : (_agentsOutdated
                        ? tr('Les agents de secours d\'abord, le maître en dernier.')
                        : tr('Android te demandera de confirmer.')),
              style: t.bodySmall?.copyWith(color: Vx.muted),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 16),
          ],
          if (_agents != null) ...[_agentsCard(t), const SizedBox(height: 12)],
          Card(
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(tr('Mise à jour de l\'appli'), style: t.titleMedium),
                  const SizedBox(height: 8),
                  if (_checking)
                    const LinearProgressIndicator()
                  else if (rel != null && !newer)
                    Text(tr('Tu as la dernière version ({0}).', [rel.version]), style: t.bodyMedium)
                  else if (rel != null) ...[
                    Text(tr('Version {0} disponible.', [rel.version]), style: t.bodyMedium),
                    const SizedBox(height: 12),
                    if (_step != null) ...[
                      LinearProgressIndicator(value: _progress == null ? null : _progress! / 100),
                      const SizedBox(height: 6),
                      Text(_step!, style: t.bodySmall),
                    ] else if (AppUpdater.supported)
                      OutlinedButton.icon(
                        icon: const Icon(Icons.system_update),
                        label: Text(tr('Installer la version {0}', [rel.version])),
                        onPressed: _install,
                      )
                    else
                      Text(tr('Télécharge-la depuis la page des versions : {0}', [rel.url]), style: t.bodySmall),
                  ],
                  if (_error != null) ...[
                    const SizedBox(height: 10),
                    Text('$_error'.replaceFirst('Bad state: ', ''), style: t.bodySmall?.copyWith(color: Vx.critical)),
                  ],
                  const SizedBox(height: 8),
                  Align(
                    alignment: Alignment.centerRight,
                    child: TextButton(onPressed: _checking ? null : _check, child: Text(tr('Vérifier'))),
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 12),
          Text(
            tr(
              'Chaque version est signée : l\'appli vérifie la signature et l\'empreinte du fichier avant de l\'installer. Les agents se mettent à jour depuis le menu : Agents et mises à jour.',
            ),
            style: t.bodySmall?.copyWith(color: Vx.muted),
          ),
        ],
      ),
    );
  }
}
