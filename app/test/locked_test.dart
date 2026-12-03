import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigix/api.dart';
import 'package:vigix/widgets/common.dart';

void main() {
  testWidgets('fonction hors offre : panneau d\'offre au lieu d\'une erreur', (tester) async {
    const e = LockedFeature(
      'Journaux, flux réseau et carte du monde sont inclus dans les offres Network et Complète.',
      'network',
    );
    await tester.pumpWidget(const MaterialApp(home: Scaffold(body: ErrorText(e))));
    expect(find.text('Offre Network'), findsOneWidget);
    expect(find.textContaining('Network et Complète'), findsOneWidget);
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: ErrorView(error: e, onRetry: () {}),
        ),
      ),
    );
    expect(find.text('Offre Network'), findsOneWidget);
    expect(find.text('Impossible de joindre le site'), findsNothing);
    await tester.pumpWidget(const MaterialApp(home: Scaffold(body: ErrorText('Erreur de l\'agent (HTTP 500).'))));
    expect(find.text('Erreur de l\'agent (HTTP 500).'), findsOneWidget);
  });
}
