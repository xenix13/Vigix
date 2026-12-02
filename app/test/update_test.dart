import 'dart:convert';

import 'package:cryptography/cryptography.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigix/screens/agents.dart';
import 'package:vigix/screens/home.dart' show demoSite;
import 'package:vigix/update/releases.dart';
import 'package:vigix/update/update_check.dart';

void main() {
  test('message du bandeau de mise à jour', () {
    const rel = ReleaseInfo(version: '0.15.0', notes: '', url: '', prerelease: true, assets: {});
    expect(
      const UpdateNotice(rel, app: true, agents: 3).message,
      'Vigix 0.15.0 est disponible (l\'appli et 3 agents).',
    );
    expect(const UpdateNotice(rel, app: false, agents: 1).message, 'Vigix 0.15.0 est disponible (1 agent).');
    expect(const UpdateNotice(rel, app: true, agents: 0).message, 'Vigix 0.15.0 est disponible (l\'appli).');
  });

  test('comparaison des versions (comme l’agent)', () {
    expect(compareVersions('0.13.2', '0.13.1'), 1);
    expect(compareVersions('0.9.0', '0.10.0'), -1);
    expect(compareVersions('1.0.0-rc1', '1.0.0'), -1);
    expect(compareVersions('0.13.2', '0.13.2'), 0);
  });

  test('liste des empreintes : signature vérifiée, falsification refusée', () async {
    final algo = Ed25519();
    final kp = await algo.newKeyPair();
    final pub = base64.encode((await kp.extractPublicKey()).bytes);
    const sums = 'abc123  vigix-android.apk\ndef456  vigix-linux-amd64.tar.gz\n';
    final sig = base64.encode((await algo.sign(utf8.encode(sums), keyPair: kp)).bytes);
    final m = await verifySums(sums, sig, key: pub);
    expect(m['vigix-android.apk'], 'abc123');
    await expectLater(verifySums('${sums}000  pirate.apk\n', sig, key: pub), throwsStateError);
    final other = base64.encode((await (await algo.newKeyPair()).extractPublicKey()).bytes);
    await expectLater(verifySums(sums, sig, key: other), throwsStateError);
    await expectLater(verifySums(sums, sig, key: ''), throwsStateError);
  });

  testWidgets('pile en démo : versions et mise à jour', (tester) async {
    tester.view.physicalSize = const Size(1080, 5000);
    tester.view.devicePixelRatio = 2.5;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(body: AgentsView(site: demoSite())),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Version 0.14.0 disponible'), findsOneWidget);
    await tester.tap(find.text('Mettre à jour la pile en 0.14.0'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Mettre à jour'));
    await tester.pump(const Duration(seconds: 5));
    await tester.pumpAndSettle();
    expect(find.text('Tous les agents sont à jour (0.14.0)'), findsOneWidget);
  });
}
