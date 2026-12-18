import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';
import '../theme/palette.dart';
import '../widgets/common.dart';
import '../i18n.dart';

/// Envoi des journaux vers un serveur syslog (NAS, rsyslog, SIEM…) ou Graylog, pour tout le site.
class LogForwardScreen extends StatefulWidget {
  final Site site;
  const LogForwardScreen({super.key, required this.site});

  @override
  State<LogForwardScreen> createState() => _LogForwardScreenState();
}

class _LogForwardScreenState extends State<LogForwardScreen> {
  late final VigixApi _api = VigixApi(widget.site);
  final _host = TextEditingController();
  final _port = TextEditingController(text: '514');
  String _format = 'syslog';
  String _protocol = 'udp';
  String _level = 'info';
  bool _enabled = false;
  ForwardView? _view;
  Object? _error;
  bool _loading = true, _saving = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _host.dispose();
    _port.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    try {
      final v = await _api.logForward();
      if (!mounted) return;
      setState(() {
        _view = v;
        _loading = false;
        _error = null;
        final c = v.hub.config;
        _enabled = c != null;
        if (c != null) {
          _format = c.format;
          _host.text = c.host;
          _port.text = '${c.port}';
          _protocol = c.protocol;
          _level = c.minLevel;
        }
      });
    } catch (e) {
      if (mounted) {
        setState(() {
          _error = e;
          _loading = false;
        });
      }
    }
  }

  Future<void> _save() async {
    final messenger = ScaffoldMessenger.of(context);
    ForwardConfig? cfg;
    if (_enabled) {
      final port = int.tryParse(_port.text.trim());
      if (_host.text.trim().isEmpty || port == null) {
        messenger.showSnackBar(SnackBar(content: Text(tr('Indique l\'adresse et le port du serveur.'))));
        return;
      }
      cfg = ForwardConfig(format: _format, host: _host.text.trim(), port: port, protocol: _protocol, minLevel: _level);
    }
    setState(() => _saving = true);
    try {
      final v = await _api.setLogForward(cfg);
      if (!mounted) return;
      setState(() => _view = v);
      final failed = v.agents.where((a) => a.$3.isNotEmpty).length;
      messenger.showSnackBar(
        SnackBar(
          content: Text(
            cfg == null
                ? tr('Envoi des journaux arrêté.')
                : failed == 0
                ? tr('Envoi des journaux réglé sur tous les agents du site.')
                : tr('Réglé, sauf sur {0} agent{1} injoignable{2}.', [
                    failed,
                    failed > 1 ? 's' : '',
                    failed > 1 ? 's' : '',
                  ]),
          ),
        ),
      );
    } on VigixException catch (e) {
      messenger.showSnackBar(SnackBar(content: Text(e.message)));
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  /// Format ou transport changé : le port suit, sauf s'il a été modifié à la main.
  void _change({String? format, String? protocol}) {
    final wasDefault =
        int.tryParse(_port.text.trim()) == ForwardConfig.defaultPort(_format, _protocol) || _port.text.trim().isEmpty;
    setState(() {
      _format = format ?? _format;
      _protocol = protocol ?? _protocol;
      if (wasDefault) _port.text = '${ForwardConfig.defaultPort(_format, _protocol)}';
    });
  }

  String get _help {
    if (_format == 'gelf') {
      return switch (_protocol) {
        'udp' => tr('Dans Graylog : System → Inputs → « GELF UDP ».'),
        'tcp' => tr('Dans Graylog : entrée « GELF TCP ». Aucune ligne perdue si le réseau sature.'),
        _ => tr('Entrée « GELF TCP » avec TLS activé (certificat reconnu).'),
      };
    }
    final kind = _format == 'syslog'
        ? tr('Format récent (RFC 5424, « IETF » sur un NAS Synology).')
        : tr('Ancien format (RFC 3164, « BSD ») : pour les serveurs qui n\'acceptent que lui.');
    return '$kind ${switch (_protocol) {
      'udp' => tr('UDP : le plus simple, accepté partout.'),
      'tcp' => tr('TCP : aucune ligne perdue si le réseau sature.'),
      _ => tr('TCP chiffré (TLS, port 6514) : certificat du serveur reconnu par l\'agent.'),
    }}';
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    return Scaffold(
      appBar: AppBar(title: Text(tr('Envoi des journaux'))),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : _error != null
          ? ErrorView(error: _error, onRetry: _load)
          : ListView(
              padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
              children: [
                Text(
                  tr(
                    'Chaque agent du site envoie aussi ses journaux à ton serveur : NAS (Synology, QNAP), rsyslog, syslog-ng, SIEM ou Graylog. Vigix les garde quand même 7 jours de son côté.',
                  ),
                  style: t.bodyMedium?.copyWith(color: Vx.muted, height: 1.4),
                ),
                const SizedBox(height: 8),
                SwitchListTile(
                  contentPadding: EdgeInsets.zero,
                  title: Text(tr('Envoyer les journaux vers un serveur')),
                  value: _enabled,
                  onChanged: (v) => setState(() => _enabled = v),
                ),
                if (_enabled) ...[
                  DropdownButtonFormField<String>(
                    key: const Key('forward-format'),
                    initialValue: _format,
                    isExpanded: true,
                    decoration: InputDecoration(labelText: tr('Type de serveur')),
                    items: [
                      DropdownMenuItem(value: 'syslog', child: Text(tr('Syslog (NAS, rsyslog, SIEM…)'))),
                      DropdownMenuItem(value: 'syslog-bsd', child: Text(tr('Syslog, ancien format (BSD)'))),
                      DropdownMenuItem(value: 'gelf', child: Text('Graylog (GELF)')),
                    ],
                    onChanged: (v) => _change(format: v),
                  ),
                  const SizedBox(height: 12),
                  TextField(
                    key: const Key('forward-host'),
                    controller: _host,
                    decoration: InputDecoration(
                      labelText: tr('Adresse du serveur'),
                      hintText: tr('nas.entreprise.lan ou 192.168.1.50'),
                    ),
                    keyboardType: TextInputType.url,
                    autocorrect: false,
                  ),
                  const SizedBox(height: 12),
                  TextField(
                    key: const Key('forward-port'),
                    controller: _port,
                    decoration: InputDecoration(
                      labelText: 'Port',
                      helperText: tr('Par défaut {0}', [ForwardConfig.defaultPort(_format, _protocol)]),
                    ),
                    keyboardType: TextInputType.number,
                  ),
                  const SizedBox(height: 16),
                  Text('Transport', style: t.labelLarge),
                  const SizedBox(height: 6),
                  SegmentedButton<String>(
                    segments: [
                      ButtonSegment(value: 'udp', label: Text('UDP')),
                      ButtonSegment(value: 'tcp', label: Text('TCP')),
                      ButtonSegment(value: 'tls', label: Text(tr('TCP chiffré'))),
                    ],
                    selected: {_protocol},
                    showSelectedIcon: false,
                    onSelectionChanged: (s) => _change(protocol: s.first),
                  ),
                  const SizedBox(height: 4),
                  Text(_help, style: t.bodySmall?.copyWith(color: Vx.muted)),
                  const SizedBox(height: 16),
                  DropdownButtonFormField<String>(
                    initialValue: _level,
                    isExpanded: true,
                    decoration: InputDecoration(labelText: tr('Envoyer à partir de')),
                    items: [
                      DropdownMenuItem(value: 'erreur', child: Text(tr('Erreurs seulement'))),
                      DropdownMenuItem(value: 'avertissement', child: Text(tr('Avertissements et erreurs'))),
                      DropdownMenuItem(value: 'info', child: Text(tr('Informations et plus graves'))),
                      DropdownMenuItem(value: 'debug', child: Text(tr('Tout (débogage compris)'))),
                    ],
                    onChanged: (v) => setState(() => _level = v ?? 'info'),
                  ),
                ],
                const SizedBox(height: 20),
                FilledButton.icon(
                  key: const Key('forward-save'),
                  onPressed: _saving ? null : _save,
                  icon: _saving
                      ? const SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2))
                      : const Icon(Icons.check),
                  label: Text(tr('Enregistrer pour tout le site')),
                ),
                if (_view != null && (_view!.hub.config != null || _view!.agents.isNotEmpty)) ...[
                  SectionTitle(tr('Agents du site')),
                  Card(
                    child: Column(
                      children: [
                        _AgentTile(host: 'Hub', status: _view!.hub, error: ''),
                        for (final a in _view!.agents) ...[
                          const Divider(height: 1, indent: 56),
                          _AgentTile(host: a.$1, status: a.$2, error: a.$3),
                        ],
                      ],
                    ),
                  ),
                ],
              ],
            ),
    );
  }
}

class _AgentTile extends StatelessWidget {
  final String host;
  final ForwardStatus? status;
  final String error;
  const _AgentTile({required this.host, required this.status, required this.error});

  @override
  Widget build(BuildContext context) {
    final s = status;
    final (icon, color, text) = switch (s) {
      _ when error.isNotEmpty => (Icons.cloud_off, Vx.critical, tr('Injoignable : {0}', [error])),
      null => (Icons.help_outline, Vx.muted, tr('État inconnu')),
      _ when s.config == null => (Icons.pause_circle_outline, Vx.muted, tr('Envoi arrêté')),
      _ when s.error.isNotEmpty => (Icons.error_outline, Vx.critical, s.error),
      _ => (
        Icons.check_circle_outline,
        Vx.ok,
        tr('{0} ligne{1} envoyée{2}{3}{4}', [
          s.sent,
          s.sent > 1 ? 's' : '',
          s.sent > 1 ? 's' : '',
          s.lastOk != null ? tr(' · dernière {0}', [_ago(s.lastOk!)]) : '',
          s.dropped > 0 ? tr(' · {0} perdue{1}', [s.dropped, s.dropped > 1 ? 's' : '']) : '',
        ]),
      ),
    };
    return ListTile(
      leading: Icon(icon, color: color),
      title: Text(host),
      subtitle: Text(text, maxLines: 2, overflow: TextOverflow.ellipsis),
    );
  }

  static String _ago(DateTime t) {
    final d = DateTime.now().difference(t);
    if (d.inSeconds < 60) return tr('il y a {0} s', [d.inSeconds]);
    if (d.inMinutes < 60) return tr('il y a {0} min', [d.inMinutes]);
    return tr('il y a {0} h', [d.inHours]);
  }
}
