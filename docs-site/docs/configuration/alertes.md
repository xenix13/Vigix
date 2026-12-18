# Alertes

## Quand une alerte part

- La **première collecte** sert de référence : rien n'est envoyé au démarrage. Une VM déjà arrêtée au démarrage de l'agent n'alerte pas ; une VM qui s'arrête ensuite, oui.
- Une panne est annoncée après **`alert_after` échecs consécutifs** (3 par défaut), soit 1 min 30 avec l'intervalle de 30 s. Un raté isolé ne réveille personne.
- Le **retour à la normale** est annoncé dès la première vérification réussie.
- Seul le **hub** envoie les alertes du site : pas de doublon quand plusieurs agents voient la même panne.

Pour des alertes plus rapides (environ 30 s) :

```yaml
interval: 15s
alert_after: 2
```

## Le diagnostic

Quand un équipement tombe, ceux qui sont branchés derrière tombent avec lui. Chaque alerte indique alors sa **cause probable** :

> 💡 NAS ne répond plus depuis 14 h 02 ; cause probable : Switch bureau, dont il dépend, est tombé à 14 h 01 ; 6 appareils derrière Switch bureau sont touchés.

Dans l'appli, le bloc **Diagnostic** de l'accueil place les causes en tête, avec le nombre d'appareils touchés : on sait tout de suite par où commencer. Les dépendances viennent de la carte physique (**Branché sur…** et SNMP). Le diagnostic cite aussi la dernière ligne de journal utile avant la panne. Inclus dans les offres Pro et Entreprise.

## Les canaux

Tous facultatifs et cumulables. **Teste-les** après chaque modification :

```bash
vigix test-alert
```

Chaque canal affiche ✔, ou ✘ avec la raison de l'échec.

### Appli Vigix

Activée par l'appairage. Alertes chiffrées de bout en bout. Voir [Appairer un site](../appli/appairage.md#notifications).

### E-mail

```yaml
email:
  host: smtp.office365.com
  port: 587
  username: alertes@exemple.fr
  password: "mot-de-passe-d-application"
  to: [admin@exemple.fr, technicien@exemple.fr]
```

- **Microsoft 365** : `smtp.office365.com`, port 587. L'option « SMTP authentifié » doit être autorisée pour la boîte utilisée.
- **Gmail** : `smtp.gmail.com`, port 587, avec un mot de passe d'application (validation en deux étapes requise).
- Vigix refuse d'envoyer si le serveur ne chiffre pas la connexion.

### ntfy

```yaml
ntfy:
  url: "https://ntfy.sh/vigix-un-nom-long-et-secret"
```

Sur ntfy.sh, quiconque connaît le nom du sujet peut lire les alertes : choisis un nom long et imprévisible (`vigix setup` en génère un), ou utilise ton propre serveur ntfy avec `token`.

### Telegram

```yaml
telegram:
  token: "123456789:AAH..."
  chat_id: "123456789"
```

Crée le bot avec @BotFather (`/newbot`). Pour trouver `chat_id` : envoie un message au bot, ouvre `https://api.telegram.org/bot<TOKEN>/getUpdates` et relève `chat.id`.

### Webhooks

```yaml
webhooks:
  - url: "https://discord.com/api/webhooks/xxx/yyy"
    format: discord
  - url: "https://outil-de-tickets.exemple.fr/api/vigix"
    format: json
```

| Format | Pour |
|---|---|
| `teams` | Microsoft Teams : dans le canal, **Workflows** → « Publier dans un canal quand une requête webhook est reçue », puis colle l'adresse du flux |
| `discord` | Discord : Paramètres du salon → Intégrations → Webhooks |
| `slack` | Slack, et les outils compatibles : Mattermost, Rocket.Chat |
| `googlechat` | Google Chat : Applications et intégrations → Webhooks |
| `json` | Tout le reste (voir ci-dessous) |

Le format `json` envoie en POST : `site`, `target`, `title`, `message`, `status` (`ok`, `warning`, `critical`), `recovery`, `time`. Utile pour un outil de tickets, Home Assistant, n8n ou Node-RED.

## Couper les alertes d'un élément

Dans l'appli, touche l'élément → désactive **Surveiller : alertes et diagnostic**. Il reste mesuré et affiché, mais n'alerte plus. Le hub l'ajoute à la liste `muted` de sa configuration.

Les appareils trouvés par le scan qui ne sont ni des hôtes ni des équipements réseau (téléphones, postes, imprimantes, objets connectés) sont ajoutés **sans alerte** par défaut (`alert: false`). Active-les un par un si besoin.

## Historique

Chaque incident est gardé **90 jours**, avec son début, sa fin et sa durée : ☰ → **Historique des incidents**, ou depuis la fiche d'un élément.
