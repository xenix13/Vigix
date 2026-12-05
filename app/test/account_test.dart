import 'dart:convert';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import 'package:vigix/account/account.dart';
import 'package:vigix/account/sync.dart';
import 'package:vigix/account/vault_crypto.dart';
import 'package:vigix/models.dart';
import 'package:vigix/screens/account.dart';
import 'package:vigix/store.dart';

/// Faux serveur de comptes, au comportement de server/src/app.ts (essentiel).
class FakeServer {
  final accounts = <String, Map<String, dynamic>>{}; // email → compte
  final sessions = <String, String>{}; // jeton → email
  final checkouts = <String>[];
  final keys = <String>[]; // sites ayant reçu une clé
  final alloc = <String, int>{}; // site → agents attribués
  int _n = 0;

  Future<(int, String)> call(String method, String url, {String? token, Object? body}) async {
    final b = (body as Map?)?.cast<String, dynamic>() ?? {};
    final path = Uri.parse(url).path;
    (int, String) ok(Object o) => (200, jsonEncode(o));
    (int, String) err(int s, String m) => (s, jsonEncode({'error': m}));
    final me = sessions[token];
    final acc = me == null ? null : accounts[me];
    switch ('$method $path') {
      case 'GET /v1/plans':
        return ok({
          'payment': true,
          'year_months': 10,
          'plans': [
            {
              'plan': 'pro',
              'price_eur': 9,
              'included': 5,
              'extra_eur': 2.5,
              'multi_site': false,
              'available': true,
              'available_year': true,
            },
            {
              'plan': 'enterprise',
              'price_eur': 29,
              'included': 10,
              'extra_eur': 3,
              'multi_site': true,
              'available': true,
              'available_year': true,
            },
          ],
        });
      case 'POST /v1/auth/prelogin':
        return ok({'kdf_iter': accounts[b['email']]?['kdf'] ?? 300000});
      case 'POST /v1/auth/register':
        if (accounts.containsKey(b['email'])) return err(409, 'Un compte existe déjà avec cette adresse.');
        accounts[b['email']] = {
          'id': 'acc${_n++}',
          'auth': b['auth_hash'],
          'kdf': b['kdf_iter'],
          'wrapped': b['wrapped_key'],
          'escrow': b['vault_key'],
          'version': 1,
          'data': '',
          'sub': {'plan': 'pro', 'status': 'trial', 'period_end': _now() + 15 * 86400, 'agents': 5},
        };
        return _session(b['email'] as String);
      case 'POST /v1/auth/login':
        final a = accounts[b['email']];
        if (a == null || a['auth'] != b['auth_hash']) return err(401, 'Adresse ou mot de passe incorrect.');
        return _session(b['email'] as String);
      case 'POST /v1/auth/logout':
        sessions.remove(token);
        return ok({'ok': true});
      case 'POST /v1/auth/reset/start':
        return ok({'sent': true});
      case 'POST /v1/auth/reset/verify':
        if (b['code'] != '424242') return err(400, 'Code incorrect.');
        return ok({'reset_token': 'r-${b['email']}', 'vault_key': accounts[b['email']]?['escrow']});
      case 'POST /v1/auth/reset/finish':
        final mail = (b['reset_token'] as String).substring(2);
        final a = accounts[mail]!;
        a['auth'] = b['auth_hash'];
        a['wrapped'] = b['wrapped_key'];
        if (b['keep'] != true) a['data'] = '';
        return _session(mail);
    }
    if (acc == null) return err(401, 'Session expirée. Reconnecte-toi.');
    switch ('$method $path') {
      case 'GET /v1/vault':
        return ok({'version': acc['version'], 'data': acc['data'], 'wrapped_key': acc['wrapped']});
      case 'PUT /v1/vault':
        if (b['base_version'] != acc['version']) {
          return (
            409,
            jsonEncode({'error': 'Coffre modifié ailleurs.', 'version': acc['version'], 'data': acc['data']}),
          );
        }
        acc['version'] = (acc['version'] as int) + 1;
        acc['data'] = b['data'];
        return ok({'version': acc['version']});
      case 'POST /v1/auth/password':
        if (acc['auth'] != b['old_auth_hash']) return err(403, 'Mot de passe actuel incorrect.');
        acc['auth'] = b['auth_hash'];
        acc['wrapped'] = b['wrapped_key'];
        return ok({'ok': true});
      case 'GET /v1/subscription':
        return ok(acc['sub']);
      case 'POST /v1/subscription/cancel':
        (acc['sub'] as Map)['status'] = 'canceled';
        return ok(acc['sub']);
      case 'POST /v1/billing/checkout':
        checkouts.add('${b['plan']}×${b['agents']}×${b['period']}');
        return ok({'url': 'https://checkout.stripe.com/c/${b['plan']}'});
      case 'POST /v1/billing/agents':
        (acc['sub'] as Map)['agents'] = b['agents'];
        return ok(acc['sub']);
      case 'POST /v1/sites/key':
        keys.add(b['site'] as String);
        return ok({'key': 'cle-${b['site']}'});
      case 'GET /v1/sites':
      case 'POST /v1/sites/cover':
      case 'POST /v1/sites/agents':
        final sub = acc['sub'] as Map;
        final pool = (sub['agents'] as int?) ?? 0;
        final multi = sub['plan'] == 'enterprise';
        if (path.endsWith('cover') && b['covered'] == true) {
          if (!multi) alloc.clear();
          alloc[b['site'] as String] = multi ? pool - alloc.values.fold(0, (a, x) => a + x) : pool;
        } else if (path.endsWith('cover')) {
          alloc.remove(b['site']);
        }
        if (path.endsWith('agents')) alloc[b['site'] as String] = b['agents'] as int;
        return ok({
          'plan': sub['plan'],
          'multi_site': multi,
          'agents': pool,
          'given': alloc.values.fold(0, (a, x) => a + x),
          'sites': [
            for (final k in keys) {'site': k, 'label': k, 'agents': alloc[k] ?? 0, 'covered': (alloc[k] ?? 0) > 0},
          ],
        });
      case 'POST /v1/billing/portal':
        return ok({'url': 'https://billing.stripe.com/p/1'});
      case 'GET /v1/license':
        return ok({'license': 'corps.signature', 'account_id': acc['id'], 'issued': _now(), 'plan': 'pro'});
    }
    return err(404, 'Introuvable.');
  }

  int _now() => DateTime.now().millisecondsSinceEpoch ~/ 1000;

  (int, String) _session(String email) {
    final t = 'jeton${_n++}';
    sessions[t] = email;
    final a = accounts[email]!;
    return (200, jsonEncode({'token': t, 'email': email, 'wrapped_key': a['wrapped'], 'vault_version': a['version']}));
  }
}

Site site(String id, String name) =>
    Site(id: id, name: name, url: 'https://$id:9100', token: 't-$id', fingerprint: 'AB');

/// Une appli : son stockage chiffré, ses sites, son compte.
Future<(SiteStore, AccountService)> app(FakeServer srv, Map<String, String> storage) async {
  FlutterSecureStorage.setMockInitialValues(storage);
  final store = SiteStore();
  await store.load();
  final acc = AccountService(transport: srv.call, baseUrl: 'https://comptes.test', store: store);
  await acc.load();
  return (store, acc);
}

void main() {
  test('fusion : le plus récent gagne, les suppressions aussi', () {
    final a = SyncData(
      sites: {'1': site('1', 'Maison').toJson(), '2': site('2', 'Bureau').toJson()},
      updated: {'1': 100, '2': 100},
    );
    final b = SyncData(
      sites: {'1': site('1', 'Maison (renommé)').toJson(), '3': site('3', 'Parents').toJson()},
      updated: {'1': 200, '3': 150},
      deleted: {'2': 300},
    );
    final t0 = DateTime.fromMillisecondsSinceEpoch(1000);
    final m = mergeSync(a, b, now: t0);
    expect(m.sites.keys.toSet(), {'1', '3'});
    expect(m.sites['1']!['name'], 'Maison (renommé)');
    expect(m.deleted, {'2': 300});
    // Un site recréé après sa suppression revient.
    final c = mergeSync(
      m,
      SyncData(sites: {'2': site('2', 'Bureau').toJson()}, updated: {'2': 400}),
      now: t0,
    );
    expect(c.sites.containsKey('2'), isTrue);
    expect(c.deleted.containsKey('2'), isFalse);
  });

  test('chiffrement : aller-retour, mauvaise clé refusée', () async {
    final k = await deriveKeys('Moi@Exemple.fr', 'un mot de passe', 100000);
    final same = await deriveKeys('moi@exemple.fr', 'un mot de passe', 100000);
    expect(k.authHash, same.authHash);
    final other = await deriveKeys('moi@exemple.fr', 'autre mot de passe', 100000);
    expect(other.authHash, isNot(k.authHash));
    expect(k.encKey, isNot(equals(base64Url.decode('${k.authHash}='))));
    final vault = randomKey();
    final wrapped = await sealBytes(k.encKey, vault);
    expect(await openBytes(same.encKey, wrapped), vault);
    await expectLater(openBytes(other.encKey, wrapped), throwsA(anything));
    expect(await openJson(vault, await sealJson(vault, {'a': 1})), {'a': 1});
  });

  test('deux applis sur le même compte : sites retrouvés et synchronisés', () async {
    final srv = FakeServer();
    final phoneStorage = <String, String>{};
    var (phoneStore, phone) = await app(srv, phoneStorage);
    await phoneStore.add(site('maison', 'Maison'));
    await phone.register('moi@exemple.fr', 'mot de passe solide');
    expect(phone.signedIn, isTrue);
    expect(phone.subscription.status, 'trial');
    expect(phone.subscription.daysLeft(), 15);
    // Le serveur ne voit que du chiffré.
    final stored = srv.accounts['moi@exemple.fr']!['data'] as String;
    expect(stored, isNotEmpty);
    expect(stored.contains('t-maison'), isFalse);

    // Le PC se connecte : il retrouve le site.
    final (pcStore, pc) = await app(srv, {});
    await expectLater(pc.login('moi@exemple.fr', 'mauvais mot de passe'), throwsA(isA<AccountException>()));
    await pc.login('moi@exemple.fr', 'mot de passe solide');
    expect(pcStore.sites.map((s) => s.name), ['Maison']);
    expect(pcStore.sites.single.token, 't-maison');

    // Le PC ajoute un site et supprime l'autre ; le téléphone suit.
    await pcStore.add(site('bureau', 'Bureau'));
    await pcStore.remove(pcStore.sites.firstWhere((s) => s.id == 'maison'));
    await pc.sync();
    FlutterSecureStorage.setMockInitialValues(phoneStorage);
    await phone.sync();
    expect(phoneStore.sites.map((s) => s.name), ['Bureau']);

    // Écritures croisées : le téléphone écrit pendant que le PC a une version en retard.
    await phoneStore.rename(phoneStore.sites.single, 'Bureau Marseille');
    await phone.sync();
    await pcStore.add(site('parents', 'Parents'));
    await pc.sync(); // conflit 409 → fusion → réécriture
    await phone.sync();
    expect(phoneStore.sites.map((s) => s.name).toSet(), {'Bureau Marseille', 'Parents'});
    expect(pcStore.sites.map((s) => s.name).toSet(), {'Bureau Marseille', 'Parents'});

    // Changement de mot de passe : les sites restent lisibles.
    await phone.changePassword('mot de passe solide', 'nouveau mot de passe');
    final (otherStore, other) = await app(srv, {});
    await other.login('moi@exemple.fr', 'nouveau mot de passe');
    expect(otherStore.sites.length, 2);

    // Session gardée après redémarrage de l'appli.
    (phoneStore, phone) = await app(srv, phoneStorage);
    expect(phone.signedIn, isTrue);
    expect(phone.email, 'moi@exemple.fr');

    await phone.cancel();
    expect(phone.subscription.status, 'canceled');
    await phone.signOut();
    expect(phone.signedIn, isFalse);
    expect(phoneStore.sites, isNotEmpty); // les sites restent dans l'appli
  });

  test('mot de passe oublié sur un nouvel appareil : les sites sont conservés', () async {
    final srv = FakeServer();
    final (store, phone) = await app(srv, {});
    await store.add(site('maison', 'Maison'));
    await phone.register('moi@exemple.fr', 'mot de passe solide');
    // Nouveau téléphone, mot de passe oublié.
    final (fresh, acc) = await app(srv, {});
    await acc.requestReset('moi@exemple.fr');
    await expectLater(acc.verifyReset('moi@exemple.fr', '000000'), throwsA(isA<AccountException>()));
    final ticket = await acc.verifyReset('moi@exemple.fr', '424242');
    expect(ticket.keepsSites, isTrue);
    await acc.finishReset('moi@exemple.fr', ticket, 'un tout nouveau mot');
    expect(fresh.sites.map((s) => s.name), ['Maison']);
    expect(fresh.sites.single.token, 't-maison');
    // Et l'ancien mot de passe ne sert plus.
    final (_, other) = await app(srv, {});
    await expectLater(other.login('moi@exemple.fr', 'mot de passe solide'), throwsA(isA<AccountException>()));
    await other.login('moi@exemple.fr', 'un tout nouveau mot');
  });

  test('mot de passe trop court refusé avant tout envoi', () async {
    final srv = FakeServer();
    final (_, acc) = await app(srv, {});
    await expectLater(acc.register('a@b.fr', 'court'), throwsA(isA<AccountException>()));
    expect(srv.accounts, isEmpty);
  });

  testWidgets('écran Mon compte sans serveur', (tester) async {
    FlutterSecureStorage.setMockInitialValues({});
    await tester.pumpWidget(
      MaterialApp(
        home: AccountScreen(
          account: AccountService(baseUrl: ''),
          store: SiteStore(),
        ),
      ),
    );
    expect(find.textContaining('Les comptes arrivent bientôt'), findsOneWidget);
  });

  testWidgets('écran Mon compte : création, essai, résiliation', (tester) async {
    tester.view.physicalSize = const Size(1080, 4000);
    tester.view.devicePixelRatio = 2.5;
    addTearDown(tester.view.reset);
    final srv = FakeServer();
    late SiteStore store;
    late AccountService acc;
    await tester.runAsync(() async => (store, acc) = await app(srv, {}));
    await tester.pumpWidget(
      MaterialApp(
        home: AccountScreen(account: acc, store: store),
      ),
    );

    await tester.tap(find.text('Créer un compte'));
    await tester.pump();
    expect(find.textContaining('15 jours d\'essai'), findsOneWidget);
    await tester.enterText(find.byKey(const Key('account-email')), 'moi@exemple.fr');
    await tester.enterText(find.byKey(const Key('account-password')), 'mot de passe solide');
    await tester.enterText(find.byKey(const Key('account-password2')), 'autre chose du tout');
    await tester.tap(find.text('Créer mon compte'));
    await tester.pump();
    expect(find.text('Les deux mots de passe ne correspondent pas.'), findsOneWidget);

    await tester.enterText(find.byKey(const Key('account-password2')), 'mot de passe solide');
    await tester.runAsync(() async {
      await tester.tap(find.text('Créer mon compte'));
      for (var i = 0; i < 100 && !acc.signedIn; i++) {
        await Future<void>.delayed(const Duration(milliseconds: 50));
      }
      await Future<void>.delayed(const Duration(milliseconds: 200));
    });
    await tester.pumpAndSettle();
    expect(find.text('Pro'), findsNWidgets(2)); // offre en cours + carte de l'offre à acheter
    expect(find.text('Essai'), findsOneWidget);
    expect(find.textContaining('Essai gratuit : encore 15 jours'), findsOneWidget);
    expect(find.text('Sites synchronisés'), findsOneWidget);
    // Pendant l'essai : les offres en vente, avec leur prix.
    expect(find.text('Pour continuer après l\'essai :'), findsOneWidget);
    expect(find.text('9 € / mois · 5 agents, puis 2,50 € par agent'), findsOneWidget);
    expect(find.text('29 € / mois · 10 agents, puis 3 € par agent'), findsOneWidget);
    expect(find.text('Choisir'), findsNWidgets(2));
    expect(find.text('5 agents'), findsOneWidget); // abonnement d'essai

    // Entreprise : nombre d'agents et période, prix recalculé.
    await tester.tap(find.text('Choisir').last);
    await tester.pumpAndSettle();
    expect(find.text('Entreprise : nombre d\'agents'), findsOneWidget);
    expect(find.text('29 € par mois'), findsOneWidget); // 10 agents compris
    await tester.tap(find.byKey(const Key('agents-plus10')));
    await tester.pump();
    expect(find.text('59 € par mois'), findsOneWidget);
    await tester.tap(find.text('À l\'année'));
    await tester.pump();
    expect(find.text('590 € par an'), findsOneWidget);
    await tester.tap(find.text('Annuler'));
    await tester.pumpAndSettle();
  });

  test('agents : Pro sur un site, réserve Entreprise répartie, nombre d\'agents modifiable', () async {
    final srv = FakeServer();
    final (store, acc) = await app(srv, {});
    await acc.register('moi@exemple.fr', 'mot de passe solide');
    final maison = site('maison', 'Maison');
    final bureau = site('bureau', 'Bureau');
    final errors = await acc.pushTo([maison, bureau]); // agents injoignables ici, mais clés demandées
    expect(errors.keys.toSet(), {'Maison', 'Bureau'});
    var c = await acc.cover(maison, true);
    expect([c.agents, c.multiSite, c.covers('maison'), c.covers('bureau')], [5, false, true, false]);
    srv.accounts['moi@exemple.fr']!['sub'] = <String, dynamic>{
      'plan': 'enterprise',
      'status': 'active',
      'period_end': DateTime.now().millisecondsSinceEpoch ~/ 1000 + 31 * 86400,
      'agents': 10,
    };
    await acc.refreshSubscription();
    await acc.setAgents(25);
    expect(acc.subscription.agents, 25);
    c = await acc.allocate(bureau, 15);
    expect([c.multiSite, c.agents, c.perSite['bureau'], c.left], [true, 25, 15, 5]);
    expect(store.sites, isEmpty);
  });

  test('paiement : page Stripe, puis nouvelle offre détectée au retour', () async {
    final srv = FakeServer();
    final (store, acc) = await app(srv, {});
    await acc.register('moi@exemple.fr', 'mot de passe solide');
    final plans = await acc.plans();
    expect(plans.map((p) => '${p.plan} ${p.price}'), [
      'pro 9 € / mois · 5 agents, puis 2,50 € par agent',
      'enterprise 29 € / mois · 10 agents, puis 3 € par agent',
    ]);
    final (pro, ent) = (plans.first, plans.last);
    expect([pro.total(8), pro.total(3), ent.total(40), ent.total(10, year: true)], [16.5, 9, 119, 290]);
    expect(await acc.checkoutUrl('enterprise', agents: 25, year: true), 'https://checkout.stripe.com/c/enterprise');
    expect(await acc.checkoutUrl('pro', agents: 5), 'https://checkout.stripe.com/c/pro');
    expect(srv.checkouts, ['enterprise×25×year', 'pro×5×month']);

    // Rien de changé (paiement abandonné).
    expect(await acc.afterPayment(tries: 2, every: Duration.zero), isFalse);
    // Stripe a prévenu le serveur : nouvelle offre, transmise aux sites.
    srv.accounts['moi@exemple.fr']!['sub'] = <String, dynamic>{
      'plan': 'pro',
      'status': 'active',
      'period_end': DateTime.now().millisecondsSinceEpoch ~/ 1000 + 31 * 86400,
      'billing': true,
    };
    expect(await acc.afterPayment(tries: 2, every: Duration.zero), isTrue);
    expect(acc.subscription.plan, 'pro');
    expect(acc.subscription.billing, isTrue);
    expect(await acc.portalUrl(), 'https://billing.stripe.com/p/1');
    expect(store.sites, isEmpty);
  });
}
