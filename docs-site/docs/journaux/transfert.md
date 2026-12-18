# Transférer les journaux

Chaque agent peut envoyer une copie de ses journaux, en continu, vers **ton** serveur : NAS Synology ou QNAP, rsyslog, syslog-ng, SIEM, Graylog. Vigix les garde quand même 7 jours de son côté.

## Régler depuis l'appli

Onglet **Journaux** → **Transfert** → active l'envoi, choisis le type de serveur, l'adresse, le transport et le niveau minimum. Le réglage est appliqué à **tous les agents du site**.

## Formats

| Type | Format | Pour |
|---|---|---|
| `syslog` (défaut) | RFC 5424, « IETF » sur un Synology | rsyslog, syslog-ng, NAS, SIEM récents |
| `syslog-bsd` | RFC 3164, « BSD » | Serveurs qui n'acceptent que l'ancien format |
| `gelf` | GELF 1.1 | Graylog (entrée « GELF UDP » ou « GELF TCP ») |

## Transports et ports par défaut

| Transport | syslog | GELF |
|---|---|---|
| UDP | 514 | 12201 |
| TCP | 514 | 12201 |
| TLS (TCP chiffré) | 6514 | 12201 |

En TCP, une ligne par message ; en TLS, chaque message est précédé de sa longueur (RFC 5425). Le certificat du serveur doit être reconnu par la machine de l'agent.

## Dans la configuration

```yaml
logs:
  forward:
    format: syslog
    host: nas.entreprise.lan
    port: 514
    protocol: udp          # udp, tcp ou tls
    min_level: info        # erreur, avertissement, info ou debug
```

## Ce que reçoit le serveur

En RFC 5424, chaque ligne garde sa machine, sa source, son niveau et sa facilité d'origine, le numéro d'événement Windows (comme identifiant du message) et des données structurées avec le site et l'agent :

```text
<83>1 2026-12-18T08:00:00.456Z srv-ad Microsoft-Windows-Security-Auditing - 4625 [vigix@32473 site="Cabinet Durand" agent="HOST-01"] Échec d'ouverture de session.
```

Les messages sur plusieurs lignes (événements Windows) sont remis sur une seule ligne.

!!! warning "Mettre à jour tous les agents d'abord"
    Les agents d'une version trop ancienne pour proposer le choix du format ne connaissent que Graylog : ils enverraient du GELF vers un serveur syslog. Mets à jour tous les agents du site avant de passer en syslog.
