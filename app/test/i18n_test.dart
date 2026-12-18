import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:vigix/i18n.dart';
import 'package:vigix/i18n_en.dart';

/// Textes passés à tr() dans le code (littéraux seulement).
Set<String> usedKeys() {
  final keys = <String>{};
  final call = RegExp(r"""\btr\(\s*(?:'((?:[^'\\]|\\.)*)'|"((?:[^"\\]|\\.)*)")""");
  for (final f in Directory('lib').listSync(recursive: true).whereType<File>()) {
    if (!f.path.endsWith('.dart') || f.path.endsWith('i18n_en.dart')) continue;
    for (final m in call.allMatches(f.readAsStringSync())) {
      final raw = m[1] ?? m[2]!;
      if (raw.contains(r'${') || RegExp(r'\$[A-Za-z_]').hasMatch(raw)) {
        fail('${f.path} : tr() avec une interpolation, utilise {0} : $raw');
      }
      keys.add(raw.replaceAll(r"\'", "'").replaceAll(r'\"', '"').replaceAll(r'\n', '\n').replaceAll(r'\$', r'$'));
    }
  }
  return keys;
}

Set<String> placeholders(String s) => {for (final m in RegExp(r'\{\d+\}').allMatches(s)) m[0]!};

void main() {
  tearDown(() => appLang.value = 'fr');

  test('chaque texte de l\'appli a sa traduction anglaise', () {
    final missing = usedKeys().where((k) => !enStrings.containsKey(k)).toList()..sort();
    expect(missing, isEmpty, reason: 'Ajoute ces textes à lib/i18n_en.dart');
  });

  test('les traductions gardent les valeurs du texte français', () {
    for (final e in enStrings.entries) {
      expect(placeholders(e.key).containsAll(placeholders(e.value)), isTrue, reason: '${e.key} → ${e.value}');
      expect(e.value.trim(), isNotEmpty, reason: e.key);
    }
  });

  test('tr remplace les valeurs et suit la langue choisie', () {
    appLang.value = 'fr';
    expect(tr('Version {0} disponible', ['1.2']), 'Version 1.2 disponible');
    appLang.value = 'en';
    expect(tr('Version {0} disponible', ['1.2']), 'Version 1.2 available');
    expect(tr('{0}/{1} à {2} h {3}', ['03', '12', '14', '05']), '12/03 at 14:05');
    expect(tr('texte sans traduction'), 'texte sans traduction');
    expect(decimal(2.5, 1), '2.5');
    appLang.value = 'fr';
    expect(decimal(2.5, 1), '2,5');
  });
}
