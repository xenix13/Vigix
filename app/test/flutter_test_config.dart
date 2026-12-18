import 'dart:async';

import 'package:vigix/i18n.dart';

/// Les tests vérifient les textes français (langue source), quelle que soit la langue de la machine.
Future<void> testExecutable(FutureOr<void> Function() testMain) async {
  debugSystemLanguage = 'fr';
  appLang.value = 'fr';
  await testMain();
}
