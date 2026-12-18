# Documentation en ligne de Vigix

Site statique (MkDocs Material) : `docs/` contient les pages en Markdown, `mkdocs.yml` le menu.

## Aperçu local

```bash
pip install -r requirements.txt
mkdocs serve            # http://127.0.0.1:8000, rechargé à chaque modification
mkdocs build --strict   # vérifie les liens et construit le site dans site/
```

## Publication sur Cloudflare Pages (gratuit)

Cloudflare → Workers & Pages → Créer → Pages → **Connecter à Git** → dépôt `xenix13/Vigix` :

| Réglage | Valeur |
|---|---|
| Branche de production | `main` |
| Commande de build | `pip install -r requirements.txt && mkdocs build --strict` |
| Répertoire de sortie | `site` |
| Répertoire racine | `docs-site` |
| Variable d'environnement | `PYTHON_VERSION` = `3.12` |

Le dépôt reste privé : seul le site construit est public. Chaque push sur `main` republie la documentation. Pour un nom de domaine à toi : Pages → Domaines personnalisés.

## Langues

Français par défaut (`page.md`), anglais à côté (`page.en.md`), publié sous `/en/` avec un sélecteur de langue (extension mkdocs-static-i18n). Une page sans version anglaise s'affiche en français dans la partie anglaise. Les titres du menu se traduisent dans `nav_translations` de `mkdocs.yml`.
