import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';
import '../theme/palette.dart';
import '../widgets/common.dart';
import '../i18n.dart';

/// Icône de chaque catégorie de journaux.
IconData logCategoryIcon(String c) => switch (c) {
  'Sécurité' => Icons.shield_outlined,
  'Système' => Icons.memory,
  'Réseau' => Icons.lan_outlined,
  'Sauvegardes' => Icons.backup_outlined,
  'Matériel' => Icons.storage,
  'Mises à jour' => Icons.system_update_alt,
  'Applications' => Icons.apps_outlined,
  'Autres' => Icons.more_horiz,
  _ => Icons.label_outline,
};

/// Règles de classement des journaux : passent avant le classement automatique.
class LogRulesScreen extends StatefulWidget {
  final VigixApi api;
  const LogRulesScreen({super.key, required this.api});

  @override
  State<LogRulesScreen> createState() => _LogRulesScreenState();
}

class _LogRulesScreenState extends State<LogRulesScreen> {
  LogCategories? _cats;
  Object? _error;
  bool _saving = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final c = await widget.api.logCategories();
      if (mounted) setState(() => _cats = c);
    } catch (e) {
      if (mounted) setState(() => _error = e);
    }
  }

  Future<void> _save(List<LogRule> rules) async {
    setState(() => _saving = true);
    final messenger = ScaffoldMessenger.of(context);
    try {
      final c = await widget.api.setLogRules(rules);
      if (mounted) setState(() => _cats = c);
      messenger.showSnackBar(
        SnackBar(content: Text(tr('Règles enregistrées, appliquées aussi aux journaux déjà reçus.'))),
      );
    } catch (e) {
      messenger.showSnackBar(
        SnackBar(content: Text(tr('Enregistrement impossible : {0}', [e is VigixException ? e.message : e]))),
      );
    }
    if (mounted) setState(() => _saving = false);
  }

  Future<void> _edit([int? i]) async {
    final c = _cats!;
    final r = await showDialog<LogRule>(
      context: context,
      builder: (_) => _RuleDialog(categories: c.categories, rule: i == null ? null : c.rules[i]),
    );
    if (r == null) return;
    final rules = [...c.rules];
    i == null ? rules.add(r) : rules[i] = r;
    await _save(rules);
  }

  @override
  Widget build(BuildContext context) {
    final c = _cats;
    final t = Theme.of(context).textTheme;
    return Scaffold(
      appBar: AppBar(title: Text(tr('Classement des journaux'))),
      floatingActionButton: c == null
          ? null
          : FloatingActionButton.extended(
              key: const Key('rule-add'),
              onPressed: _saving ? null : () => _edit(),
              icon: const Icon(Icons.add),
              label: Text(tr('Règle')),
            ),
      body: _error != null
          ? ErrorView(error: _error, onRetry: _load)
          : c == null
          ? const Center(child: CircularProgressIndicator())
          : ListView(
              padding: const EdgeInsets.fromLTRB(16, 8, 16, 96),
              children: [
                Text(
                  tr(
                    'Vigix classe chaque ligne tout seul (sécurité, système, réseau…). Tes règles passent avant : mots clés, numéros d\'événement Windows ou sources. Elles s\'appliquent à tous les agents du site, et aussi aux journaux déjà reçus.',
                  ),
                  style: t.bodySmall,
                ),
                const SizedBox(height: 12),
                if (c.rules.isEmpty)
                  Padding(
                    padding: EdgeInsets.symmetric(vertical: 24),
                    child: Text(tr('Aucune règle pour l\'instant : seul le classement automatique est utilisé.')),
                  ),
                for (var i = 0; i < c.rules.length; i++)
                  Card(
                    child: ListTile(
                      leading: Icon(logCategoryIcon(c.rules[i].category)),
                      title: Text(tr(c.rules[i].category)),
                      subtitle: Text(c.rules[i].summary),
                      onTap: _saving ? null : () => _edit(i),
                      trailing: IconButton(
                        tooltip: tr('Supprimer'),
                        icon: const Icon(Icons.delete_outline),
                        onPressed: _saving ? null : () => _save([...c.rules]..removeAt(i)),
                      ),
                    ),
                  ),
              ],
            ),
    );
  }
}

class _RuleDialog extends StatefulWidget {
  final List<String> categories;
  final LogRule? rule;
  const _RuleDialog({required this.categories, this.rule});

  @override
  State<_RuleDialog> createState() => _RuleDialogState();
}

class _RuleDialogState extends State<_RuleDialog> {
  late String _cat = widget.rule?.category ?? widget.categories.first;
  late final _custom = TextEditingController(
    text: widget.categories.contains(widget.rule?.category) ? '' : widget.rule?.category ?? '',
  );
  late final _words = TextEditingController(text: widget.rule?.keywords.join(', ') ?? '');
  late final _ids = TextEditingController(text: widget.rule?.eventIds.join(', ') ?? '');
  late final _sources = TextEditingController(text: widget.rule?.sources.join(', ') ?? '');
  late bool _own = !widget.categories.contains(widget.rule?.category ?? widget.categories.first);
  String? _error;

  @override
  void dispose() {
    for (final c in [_custom, _words, _ids, _sources]) {
      c.dispose();
    }
    super.dispose();
  }

  List<String> _list(TextEditingController c) =>
      c.text.split(',').map((s) => s.trim()).where((s) => s.isNotEmpty).toList();

  void _ok() {
    final cat = _own ? _custom.text.trim() : _cat;
    final r = LogRule(category: cat, keywords: _list(_words), eventIds: _list(_ids), sources: _list(_sources));
    if (cat.isEmpty) return setState(() => _error = tr('Donne un nom à la catégorie.'));
    if (r.keywords.isEmpty && r.eventIds.isEmpty && r.sources.isEmpty) {
      return setState(() => _error = tr('Indique au moins un mot clé, un numéro d\'événement ou une source.'));
    }
    Navigator.pop(context, r);
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: Text(widget.rule == null ? tr('Nouvelle règle') : tr('Modifier la règle')),
    content: SingleChildScrollView(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          DropdownButtonFormField<String>(
            key: const Key('rule-category'),
            initialValue: _own ? '' : _cat,
            isExpanded: true,
            decoration: InputDecoration(labelText: tr('Ranger dans')),
            items: [
              for (final c in widget.categories) DropdownMenuItem(value: c, child: Text(tr(c))),
              DropdownMenuItem(value: '', child: Text(tr('Nouvelle catégorie…'))),
            ],
            onChanged: (v) => setState(() {
              _own = v == '';
              if (v != null && v.isNotEmpty) _cat = v;
            }),
          ),
          if (_own)
            TextField(
              key: const Key('rule-custom'),
              controller: _custom,
              decoration: InputDecoration(labelText: tr('Nom de la catégorie (ex. Imprimantes)')),
            ),
          const SizedBox(height: 8),
          TextField(
            key: const Key('rule-words'),
            controller: _words,
            decoration: InputDecoration(
              labelText: tr('Mots clés'),
              helperText: tr('Séparés par des virgules ; un seul suffit'),
            ),
          ),
          TextField(
            key: const Key('rule-ids'),
            controller: _ids,
            keyboardType: TextInputType.number,
            decoration: InputDecoration(
              labelText: tr('Numéros d\'événement Windows'),
              helperText: tr('Ex. 4625, 7036'),
            ),
          ),
          TextField(
            controller: _sources,
            decoration: InputDecoration(
              labelText: 'Sources',
              helperText: tr('Programme, service ou fournisseur (ex. Veeam MP)'),
            ),
          ),
          const SizedBox(height: 8),
          Text(
            tr('Si tu remplis plusieurs champs, la ligne doit correspondre à chacun.'),
            style: TextStyle(fontSize: 12, color: Vx.muted),
          ),
          if (_error != null) ...[const SizedBox(height: 8), ErrorText(_error!)],
        ],
      ),
    ),
    actions: [
      TextButton(onPressed: () => Navigator.pop(context), child: Text(tr('Annuler'))),
      FilledButton(key: const Key('rule-ok'), onPressed: _ok, child: Text(tr('Enregistrer'))),
    ],
  );
}
