import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigix/api.dart';
import 'package:vigix/widgets/common.dart';

void main() {
  testWidgets('fonction hors offre : panneau d\'offre au lieu d\'une erreur', (tester) async {
    const e = LockedFeature(
      'Les flux réseau et la carte du monde sont inclus dans les offres Network, Complète et Entreprise.',
      'network',
    );
    await tester.pumpWidget(const MaterialApp(home: Scaffold(body: ErrorText(e))));
    expect(find.text('Offre Network'), findsOneWidget);
    expect(find.textContaining('Network, Complète et Entreprise'), findsOneWidget);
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
