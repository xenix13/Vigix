# Consommation de l'agent

Chaque agent mesure **ce qu'il coûte à sa machine** et le publie dans la section **Agent Vigix (sa propre consommation)** de la fiche de la machine. Tu n'as pas à le croire sur parole : le chiffre est sous tes yeux, avec son historique.

## Ce qui est compté

| Élément | Contenu |
|---|---|
| **Processeur** | En % d'un cœur : le processus de l'agent **et les commandes qu'il lance** (PowerShell, ping, smartctl, apt…), que `Get-Process` ou `ps` ne montrent pas. Les commandes les plus coûteuses sont nommées, avec la moyenne depuis le démarrage. |
| **Mémoire** | Mémoire de l'agent : la même valeur que la colonne WS de `Get-Process` sous Windows, la mémoire résidente sous Linux. |

Exemple : « 4,3 % d'un cœur (agent 1,8 %, commandes 2,5 %) · powershell 2,1 %, ping 0,2 %, route 0,1 % · moyenne depuis le démarrage 5,3 % ».

## Ordres de grandeur mesurés

| Machine | Processeur | Mémoire |
|---|---|---|
| Hub sous Windows Server, Hyper-V, 46 équipements suivis, journaux Windows | ≈ 4 % d'un cœur | ≈ 35 Mo |
| Agent simple sous Linux, sans rôle de hub | moins de 1 % | ≈ 15 Mo |

**Au démarrage**, pendant quelques minutes, la recherche Windows Update, la lecture de l'historique des journaux et le scan du réseau font monter la charge. C'est normal ; la valeur redescend ensuite.

## L'agent se surveille

| Seuil | État |
|---|---|
| Plus de **20 % d'un cœur en moyenne sur 10 minutes** | 🟠 « consomme beaucoup » |
| Plus de **512 Mo** de mémoire | 🟠 |

La moyenne sur 10 minutes évite une fausse alerte quand une longue commande, comme la recherche Windows Update, est comptée d'un coup à sa fin.

Si l'agent consomme trop, la ligne Processeur dit pourquoi : la commande la plus coûteuse est nommée en premier.
