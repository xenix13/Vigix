import 'package:flutter/foundation.dart';

import 'i18n_en.dart';

/// Langues de l'interface. Le français est la langue source : les textes sont écrits en français
/// dans le code et traduits à l'affichage par [tr].
const appLanguages = {'fr': 'Français', 'en': 'English'};

/// Langue affichée. Changer sa valeur reconstruit l'appli.
final appLang = ValueNotifier<String>(systemLanguage());

/// Remplace la langue du téléphone dans les tests.
@visibleForTesting
String? debugSystemLanguage;

/// Langue du téléphone si elle est proposée, sinon l'anglais.
String systemLanguage() {
  if (debugSystemLanguage != null) return debugSystemLanguage!;
  final code = PlatformDispatcher.instance.locale.languageCode;
  return appLanguages.containsKey(code) ? code : 'en';
}

bool get isEnglish => appLang.value == 'en';

final _arg = RegExp(r'\{(\d+)\}');

/// Traduit un texte de l'interface. [fr] est le texte français tel qu'écrit dans le code ;
/// `{0}`, `{1}`… y sont remplacés par [args].
String tr(String fr, [List<Object?> args = const []]) {
  final s = appLang.value == 'fr' ? fr : (enStrings[fr] ?? fr);
  if (args.isEmpty) return s;
  return s.replaceAllMapped(_arg, (m) {
    final i = int.parse(m[1]!);
    return i < args.length ? '${args[i]}' : m[0]!;
  });
}

/// Mois abrégés pour les dates courtes (« 3 févr. », « Feb 3 »).
String shortMonth(int month) => isEnglish
    ? const ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'][month - 1]
    : const ['janv.', 'févr.', 'mars', 'avr.', 'mai', 'juin', 'juil.', 'août', 'sept.', 'oct.', 'nov.', 'déc.'][month -
          1];

/// Nombre décimal à l'écrit : virgule en français, point en anglais.
String decimal(num v, int digits) {
  final s = v.toStringAsFixed(digits);
  return isEnglish ? s : s.replaceAll('.', ',');
}
