import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigix/api.dart';
import 'package:vigix/demo_logs.dart';
import 'package:vigix/screens/home.dart' show demoSite;
import 'package:vigix/screens/log_rules.dart';

void main() {
  tearDown(() => DemoLogs.rules = []);

  testWidgets('règle de classement : nouvelle catégorie par mot clé, appliquée aux journaux', (tester) async {
    await tester.binding.setSurfaceSize(const Size(420, 1200));
    final api = VigixApi(demoSite());
    await tester.pumpWidget(MaterialApp(home: LogRulesScreen(api: api)));
    await tester.pumpAndSettle();
    expect(find.textContaining('Aucune règle'), findsOneWidget);

    await tester.tap(find.byKey(const Key('rule-add')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('rule-ok')));
    await tester.pump();
    expect(find.textContaining('au moins un mot clé'), findsOneWidget);

    await tester.tap(find.byKey(const Key('rule-category')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Nouvelle catégorie…').last);
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const Key('rule-custom')), 'Multimédia');
    await tester.enterText(find.byKey(const Key('rule-words')), 'transcodage, jellyfin');
    await tester.tap(find.byKey(const Key('rule-ok')));
    await tester.pumpAndSettle();

    expect(find.text('Multimédia'), findsOneWidget);
    expect(find.text('mots : transcodage, jellyfin'), findsOneWidget);
    final res = await api.logs(query: 'cat:Multimédia');
    expect(res.total, greaterThan(0));
    expect(res.entries.every((e) => e.category == 'Multimédia'), isTrue);
  });
}
