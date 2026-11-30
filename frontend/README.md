# React + TypeScript + Vite

## Zapisywanie plansz i symulacja

W menu można zapisać planszę pod wybraną nazwą, wczytać ją lub usunąć.
Zapisywane są wymiary, aktywne kratki, ściany i punkty startowe.
Plansze są przechowywane w bazie IndexedDB lokalnie w przeglądarce,
osobno dla każdej przeglądarki i adresu aplikacji. Wyczyszczenie danych
witryny usuwa również zapisane plansze. Nazwy plansz muszą być unikalne.

Podczas symulacji przycisk „Przejdź do końca” zatrzymuje odtwarzanie
i pokazuje ostatni krok wraz ze śladem; nadal można cofać się krok po kroku.

This template provides a minimal setup to get React working in Vite with HMR and some Oxlint rules.

Currently, two official plugins are available:

- [@vitejs/plugin-react](https://github.com/vitejs/vite-plugin-react/blob/main/packages/plugin-react) uses [Oxc](https://oxc.rs)
- [@vitejs/plugin-react-swc](https://github.com/vitejs/vite-plugin-react/blob/main/packages/plugin-react-swc) uses [SWC](https://swc.rs/)

## React Compiler

The React Compiler is not enabled on this template because of its impact on dev & build performances. To add it, see [this documentation](https://react.dev/learn/react-compiler/installation).

## Expanding the Oxlint configuration

If you are developing a production application, we recommend enabling type-aware lint rules by installing `oxlint-tsgolint` and editing `.oxlintrc.json`:

```json
{
  "$schema": "./node_modules/oxlint/configuration_schema.json",
  "plugins": ["react", "typescript", "oxc"],
  "options": {
    "typeAware": true
  },
  "rules": {
    "react/rules-of-hooks": "error",
    "react/only-export-components": ["warn", { "allowConstantExport": true }]
  }
}
```

See the [Oxlint rules documentation](https://oxc.rs/docs/guide/usage/linter/rules) for the full list of rules and categories.
