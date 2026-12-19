import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_foreground_task/flutter_foreground_task.dart';
import 'package:flutter_local_notifications/flutter_local_notifications.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

import '../store.dart';
import 'listener.dart';
import '../theme/palette.dart';
import '../i18n.dart';

/// Notifications de l'appli Vigix, sans appli tierce ni serveur à soi :
/// un service Android de premier plan écoute les canaux chiffrés des sites
/// et affiche chaque alerte. (iPhone : nécessitera le service de push d'Apple.)
class PushService {
  static const _enabledKey = 'vigix.push.enabled';
  static const _sinceKey = 'vigix.push.since';
  static const _storage = FlutterSecureStorage();

  static bool get supported => !kIsWeb && defaultTargetPlatform == TargetPlatform.android;

  /// Windows : l'appli écoute les canaux elle-même, tant qu'elle est ouverte (même réduite).
  static bool get desktop => !kIsWeb && defaultTargetPlatform == TargetPlatform.windows;

  static PushListener? _desktopListener;
  static FlutterLocalNotificationsPlugin? _desktopNotifs;
  static int _desktopNextId = 1;

  /// Une notification par élément surveillé d'un site : un rappel ou le retour à la
  /// normale remplace la précédente au lieu de s'empiler. null : message sans élément.
  static int? notificationId(String siteId, Map<String, dynamic> m) {
    final target = m['target'] as String? ?? '';
    if (target.isEmpty) return null;
    var h = 0x811c9dc5; // FNV-1a 32 bits, stable d'un lancement à l'autre
    for (final c in '$siteId\u0000$target'.codeUnits) {
      h = ((h ^ c) * 0x01000193) & 0xffffffff;
    }
    return 10000 + h % 0x7fff0000; // loin de l'identifiant du service (4242)
  }

  static void init() {
    if (!supported) return;
    FlutterForegroundTask.initCommunicationPort();
    FlutterForegroundTask.init(
      androidNotificationOptions: AndroidNotificationOptions(
        channelId: 'vigix_veille',
        channelName: tr('Surveillance en arrière-plan'),
        channelDescription: tr('Notification permanente pendant que Vigix écoute les alertes'),
        onlyAlertOnce: true,
      ),
      iosNotificationOptions: const IOSNotificationOptions(showNotification: false),
      foregroundTaskOptions: ForegroundTaskOptions(
        eventAction: ForegroundTaskEventAction.repeat(5 * 60 * 1000), // relit la liste des sites
        autoRunOnBoot: true,
        autoRunOnMyPackageReplaced: true,
        allowWakeLock: true,
        allowWifiLock: true,
      ),
    );
  }

  static Future<bool> isEnabled() async => (await _storage.read(key: _enabledKey)) == 'true';

  static Future<bool> isRunning() async =>
      (desktop && _desktopListener != null) || (supported && await FlutterForegroundTask.isRunningService);

  /// Windows : notifications du système, écoute dans l'appli (relancée si un site est ajouté).
  static Future<void> _startDesktop() async {
    if (_desktopNotifs == null) {
      final n = FlutterLocalNotificationsPlugin();
      await n.initialize(
        settings: const InitializationSettings(
          windows: WindowsInitializationSettings(
            appName: 'Vigix',
            appUserModelId: 'Vigix.App',
            guid: '6b1f1e2a-7c3d-4b8e-9f21-5a4c3d2e1f00',
          ),
        ),
      );
      _desktopNotifs = n;
    }
    _desktopListener?.stop();
    _desktopListener = PushListener(
      loadSites: () async {
        final store = SiteStore();
        await store.load();
        return store.sites;
      },
      loadSince: loadSince,
      saveSince: saveSince,
      onMessage: (site, m) => _desktopNotifs?.show(
        id: notificationId(site.id, m) ?? _desktopNextId++,
        title: m['title'] as String? ?? 'Vigix',
        body: m['message'] as String? ?? '',
        notificationDetails: const NotificationDetails(windows: WindowsNotificationDetails()),
      ),
    );
    await _desktopListener!.start();
  }

  /// Active les notifications : autorisations, puis démarrage du service.
  static Future<String?> enable(int sites) async {
    if (desktop) {
      await _storage.write(key: _enabledKey, value: 'true');
      await _startDesktop();
      return null;
    }
    if (!supported) return tr('Disponible sur Android pour l\'instant.');
    final perm = await FlutterForegroundTask.requestNotificationPermission();
    if (perm != NotificationPermission.granted) {
      return tr('Autorise les notifications de Vigix dans les réglages Android.');
    }
    // Sans cette exemption, Android peut couper l'écoute quand le téléphone dort.
    if (!await FlutterForegroundTask.isIgnoringBatteryOptimizations) {
      await FlutterForegroundTask.requestIgnoreBatteryOptimization();
    }
    await _storage.write(key: _enabledKey, value: 'true');
    final title = tr('Vigix veille');
    final text = sites == 1 ? tr('Alertes de 1 site') : tr('Alertes de {0} sites', [sites]);
    final r = await FlutterForegroundTask.isRunningService
        ? await FlutterForegroundTask.updateService(notificationTitle: title, notificationText: text)
        : await FlutterForegroundTask.startService(
            serviceId: 4242,
            serviceTypes: [ForegroundServiceTypes.remoteMessaging],
            notificationTitle: title,
            notificationText: text,
            notificationIcon: const NotificationIcon(
              metaDataName: 'fr.vigix.vigix.NOTIFICATION_ICON',
              backgroundColor: Vx.accent,
            ),
            callback: pushServiceCallback,
          );
    return r is ServiceRequestSuccess ? null : tr('Démarrage du service impossible.');
  }

  static Future<void> disable() async {
    await _storage.write(key: _enabledKey, value: 'false');
    _desktopListener?.stop();
    _desktopListener = null;
    if (supported) await FlutterForegroundTask.stopService();
  }

  /// Au lancement de l'appli : relance le service s'il était activé.
  static Future<void> resume(int sites) async {
    if (desktop) {
      if (await isEnabled()) await _startDesktop();
      return;
    }
    if (supported && await isEnabled() && !await FlutterForegroundTask.isRunningService) {
      await enable(sites);
    } else if (supported && await FlutterForegroundTask.isRunningService) {
      FlutterForegroundTask.sendDataToTask('reload'); // un site a pu être ajouté
    }
  }

  static Future<String?> loadSince() => _storage.read(key: _sinceKey);
  static Future<void> saveSince(String id) => _storage.write(key: _sinceKey, value: id);
}

@pragma('vm:entry-point')
void pushServiceCallback() {
  FlutterForegroundTask.setTaskHandler(_PushTaskHandler());
}

class _PushTaskHandler extends TaskHandler {
  final _notifs = FlutterLocalNotificationsPlugin();
  PushListener? _listener;
  int _nextId = 1000;

  static final _alerts = AndroidNotificationDetails(
    'vigix_alertes',
    tr('Alertes'),
    channelDescription: tr('Pannes et problèmes détectés par Vigix'),
    importance: Importance.max,
    priority: Priority.high,
    category: AndroidNotificationCategory.alarm,
    icon: 'ic_stat_vigix',
    color: Vx.accent,
  );
  static final _recoveries = AndroidNotificationDetails(
    'vigix_retours',
    tr('Retours à la normale'),
    channelDescription: tr('Éléments revenus à la normale'),
    importance: Importance.low,
    priority: Priority.low,
    icon: 'ic_stat_vigix',
    color: Vx.ok,
  );

  @override
  Future<void> onStart(DateTime timestamp, TaskStarter starter) async {
    await _notifs.initialize(
      settings: const InitializationSettings(android: AndroidInitializationSettings('@drawable/ic_stat_vigix')),
    );
    _listener = PushListener(
      loadSites: () async {
        final store = SiteStore();
        await store.load();
        return store.sites;
      },
      loadSince: PushService.loadSince,
      saveSince: PushService.saveSince,
      onMessage: (site, m) {
        final recovery = m['recovery'] == true;
        _notifs.show(
          id: PushService.notificationId(site.id, m) ?? _nextId++,
          title: m['title'] as String? ?? 'Vigix',
          body: m['message'] as String? ?? '',
          notificationDetails: NotificationDetails(android: recovery ? _recoveries : _alerts),
        );
      },
    );
    await _listener!.start();
  }

  @override
  void onRepeatEvent(DateTime timestamp) => _listener?.restart();

  @override
  void onReceiveData(Object data) {
    if (data == 'reload') _listener?.restart();
  }

  @override
  Future<void> onDestroy(DateTime timestamp, bool isTimeout) async => _listener?.stop();
}
