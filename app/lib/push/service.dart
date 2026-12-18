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

  static Future<bool> isRunning() async => supported && await FlutterForegroundTask.isRunningService;

  /// Active les notifications : autorisations, puis démarrage du service.
  static Future<String?> enable(int sites) async {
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
    if (supported) await FlutterForegroundTask.stopService();
  }

  /// Au lancement de l'appli : relance le service s'il était activé.
  static Future<void> resume(int sites) async {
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
          id: _nextId++,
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
