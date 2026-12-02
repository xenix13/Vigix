import 'dart:convert';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import 'package:vigix/account/account.dart';
import 'package:vigix/screens/account.dart';
import 'package:vigix/store.dart';

/// Faux serveur de comptes : reproduit les réponses de server/src/app.ts.
class FakeAccounts {
  final calls = <String>[];
  String plan = 'free';
  bool sessionValid = true;

  Future<(int, String)> call(String method, String url, {String? token, Object? body}) async {
    final path = Uri.parse(url).path;
    calls.add('$method $path');
    final b = body as Map<String, dynamic>?;
    switch ('$method $path') {
      case 'POST /v1/auth/start':
        return (200, jsonEncode({'sent': false, 'test_code': '123456', 'expires_in': 600}));
      case 'POST /v1/auth/verify':
        if (b?['code'] != '123456') return (400, jsonEncode({'error': 'Code incorrect.'}));
        return (200, jsonEncode({'token': 'sess', 'email': 'moi@exemple.fr', 'plan': plan}));
      case 'GET /v1/license':
        if (token != 'sess' || !sessionValid) return (401, jsonEncode({'error': 'Session expirée. Reconnecte-toi.'}));
        final now = DateTime.now().millisecondsSinceEpoch ~/ 1000;
        return (
          200,
          jsonEncode({
            'license': 'corps.signature',
            'email': 'moi@exemple.fr',
            'plan': plan,
            'features': plan == 'free' ? [] : ['network', 'protect', 'stack'],
            'max_hosts': plan == 'free' ? 3 : 0,
            'issued': now,
            'expires': now + 30 * 86400,
          }),
        );
      case 'POST /v1/auth/logout':
        return (200, '{"ok":true}');
    }
    return (404, '{"error":"Introuvable."}');
  }
}

void main() {
  setUp(() => FlutterSecureStorage.setMockInitialValues({}));

  test('connexion par code, licence, session gardée', () async {
    final fake = FakeAccounts()..plan = 'complete';
    final acc = AccountService(transport: fake.call, baseUrl: 'https://comptes.test');
    await acc.load();
    expect(acc.signedIn, isFalse);

    final r = await acc.requestCode(' Moi@Exemple.fr ');
    expect(r.testCode, '123456');
    await expectLater(acc.verify('moi@exemple.fr', '000000'), throwsA(isA<AccountException>()));
    await acc.verify('moi@exemple.fr', '123456');
    expect(acc.signedIn, isTrue);
    expect(acc.license!.plan, 'complete');
    expect(planName(acc.license!.plan), 'Complète');

    // Rechargée depuis le stockage chiffré.
    final again = AccountService(transport: fake.call, baseUrl: 'https://comptes.test');
    await again.load();
    expect(again.signedIn, isTrue);
    expect(again.license!.features, contains('protect'));

    // Licence récente : pas de nouvel appel au serveur à l'ouverture.
    fake.calls.clear();
    await again.renewAndPush([]);
    expect(fake.calls, isEmpty);

    await again.signOut();
    expect(again.signedIn, isFalse);
    expect(fake.calls, contains('POST /v1/auth/logout'));
  });

  test('session refusée par le serveur : déconnecté', () async {
    final fake = FakeAccounts();
    final acc = AccountService(transport: fake.call, baseUrl: 'https://comptes.test');
    await acc.load();
    await acc.verify('a@b.fr', '123456');
    fake.sessionValid = false;
    await expectLater(acc.refresh(), throwsA(isA<AccountException>()));
    expect(acc.signedIn, isFalse);
  });

  test('sans serveur configuré, rien ne part', () async {
    final acc = AccountService(baseUrl: '');
    await acc.load();
    expect(acc.available, isFalse);
    await expectLater(acc.requestCode('a@b.fr'), throwsA(isA<AccountException>()));
    await acc.renewAndPush([]); // silencieux
  });

  testWidgets('écran Mon compte : code de test puis offre', (tester) async {
    final fake = FakeAccounts()..plan = 'network';
    final acc = AccountService(transport: fake.call, baseUrl: 'https://comptes.test');
    final store = SiteStore();
    await tester.runAsync(() async {
      await acc.load();
      await store.load();
    });
    await tester.pumpWidget(
      MaterialApp(
        home: AccountScreen(account: acc, store: store),
      ),
    );

    await tester.enterText(find.byKey(const Key('account-email')), 'moi@exemple.fr');
    await tester.tap(find.text('Recevoir un code'));
    await tester.pumpAndSettle();
    expect(find.textContaining('Ton code est 123456'), findsOneWidget);

    await tester.enterText(find.byKey(const Key('account-code')), '123456');
    await tester.tap(find.text('Se connecter'));
    await tester.pumpAndSettle();
    expect(find.text('moi@exemple.fr'), findsOneWidget);
    expect(find.text('Network'), findsOneWidget);
    expect(find.text('Licence sur tes sites'), findsOneWidget);
  });

  testWidgets('écran Mon compte sans serveur', (tester) async {
    final acc = AccountService(baseUrl: '');
    await tester.pumpWidget(
      MaterialApp(
        home: AccountScreen(account: acc, store: SiteStore()),
      ),
    );
    expect(find.textContaining('Les comptes arrivent bientôt'), findsOneWidget);
  });
}
