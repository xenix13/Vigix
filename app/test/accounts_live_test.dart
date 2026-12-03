// ignore_for_file: avoid_print

import 'dart:io';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:vigix/account/account.dart';
import 'package:vigix/api.dart';
import 'package:vigix/models.dart';
import 'package:vigix/store.dart';

/// Essai réel : serveur de comptes (wrangler dev) + agent.
/// VIGIX_ACCOUNTS_LIVE=http://localhost:8787 VIGIX_AGENT=https://127.0.0.1:18443|jeton|empreinte
void main() {
  final url = Platform.environment['VIGIX_ACCOUNTS_LIVE'];
  final agent = Platform.environment['VIGIX_AGENT'];

  test('compte réel : création, synchro entre deux applis, licence sur l\'agent', () async {
    final [aUrl, aTok, aFp] = agent!.split('|');
    final site = Site(id: 'agent-local', name: 'Agent local', url: aUrl, token: aTok, fingerprint: aFp);
    final email = 'essai${DateTime.now().millisecondsSinceEpoch}@vigix.fr';

    FlutterSecureStorage.setMockInitialValues({});
    final phoneStore = SiteStore();
    await phoneStore.load();
    await phoneStore.add(site);
    final phone = AccountService(baseUrl: url, store: phoneStore);
    await phone.load();
    final sw = Stopwatch()..start();
    await phone.register(email, 'mot de passe solide');
    print('création + synchro + licence + envoi à l\'agent : ${sw.elapsedMilliseconds} ms');
    expect(phone.subscription.status, 'trial');

    final lic = await VigixApi(site).license();
    print('agent : ${lic?.state} ${lic?.plan} essai=${lic?.trial} renouvellement auto=${lic?.autoRefresh}');
    expect(lic?.plan, 'complete');
    expect(lic?.trial, isTrue);
    expect(lic?.autoRefresh, isTrue);

    FlutterSecureStorage.setMockInitialValues({});
    final pcStore = SiteStore();
    await pcStore.load();
    final pc = AccountService(baseUrl: url, store: pcStore);
    await pc.load();
    await pc.login(email, 'mot de passe solide');
    expect(pcStore.sites.single.token, aTok);
    print('PC : sites retrouvés ${pcStore.sites.map((s) => s.name).toList()}');
  }, skip: url == null || agent == null ? 'VIGIX_ACCOUNTS_LIVE / VIGIX_AGENT non définis' : null);
}
