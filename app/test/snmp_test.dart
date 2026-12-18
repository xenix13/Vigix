import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vigix/api.dart';
import 'package:vigix/screens/home.dart' show demoSite;
import 'package:vigix/screens/snmp.dart';

void main() {
  testWidgets('ports du switch en SNMP : débits, appareils branchés, ports inactifs', (tester) async {
    await tester.binding.setSurfaceSize(const Size(420, 2000));
    final api = VigixApi(demoSite());
    await tester.pumpWidget(
      MaterialApp(
        home: SnmpScreen(api: api, target: 'Switch bureau'),
      ),
    );
    for (var i = 0; i < 10; i++) {
      await tester.pump(const Duration(milliseconds: 50));
    }
    expect(find.text('6 ports actifs sur 8'), findsOneWidget);
    expect(find.text('NAS Synology'), findsOneWidget);
    expect(find.text('14 appareils (switch ou borne derrière)'), findsOneWidget);
    expect(find.text('↓ 62 Mb/s   ↑ 8 Mb/s'), findsOneWidget);
    expect(find.text('débranché'), findsNothing);
    await tester.tap(find.byKey(const Key('snmp-all')));
    await tester.pump();
    expect(find.text('débranché'), findsNWidgets(2));
  });

  test('carte physique : branchements lus en SNMP, ceux indiqués à la main l\'emportent', () async {
    final up = await VigixApi(demoSite()).uplinks();
    expect(up['Imprimante'], 'Switch bureau');
    expect(up['NAS Synology'], 'Switch bureau');
  });

  test('débits lisibles', () {
    expect(
      [bpsLabel(950), bpsLabel(12e3), bpsLabel(84e6), bpsLabel(1.25e9)],
      ['950 b/s', '12 kb/s', '84 Mb/s', '1,3 Gb/s'],
    );
  });
}
