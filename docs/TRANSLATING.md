# Translating pufflauncher

The menus, help lines and status messages can be shown in any language. English is built in;
Spanish (`es`) ships with the app. Pick one in **Settings → Appearance → Language**, or set
`language = "es"` in `config.toml`. Empty means the system's language (`LC_ALL`,
`LC_MESSAGES` or `LANG`, so Linux only; Windows, macOS and Android start in English).

## Add your language

1. Copy [`internal/ui/lang/es.toml`](../internal/ui/lang/es.toml) to `<config folder>/lang/<code>.toml`,
   where `<code>` is the language's two-letter code (`fr.toml`, `de.toml`, `pt.toml`). The config
   folder is where `config.toml` is (`~/.config/pufflauncher` on Linux).
2. Set `name` to the language's own name (`name = "Français"`).
3. Translate the right-hand side of each line. The left side is the English text: leave it as it is.

   ```toml
   [text]
   "Sort games by" = "Trier les jeux par"
   "Found %d games" = "%d jeux trouvés"
   ```

4. Restart pufflauncher, or pick the language again in settings.

A line you leave out, or leave empty, shows in English, so a language can be translated a bit at a
time. A file named like a built-in language (`es.toml`) changes only the lines it has.

### Rules

- Keep every `%s`, `%d`, `%v`, `%g`, `%q`, `%.0f` and `%%` in the same order: the app fills them
  in (a game's name, a count…). A line that changes them is skipped, with a warning in the log.
- Keep the key names `Enter`, `Esc`, `Tab`, `Delete`, `Del`, `←→` and `↑↓` in English: the app shows
  them as key and button icons.
- `"or click the bar"`, `"right-click"` and `"E: type the path"` are cut out of hints when a
  gamepad is used, so use the same words for them inside the longer hints.

## Ship it with the app

Put the file in `internal/ui/lang/` and run `go test ./internal/ui`. `TestLanguagesComplete` fails if
a built-in language lacks a text the UI shows (listing them, ready to paste), keeps one the UI no
longer has, or breaks a `%`-verb or key name. When you add a new text to the UI, write it as
`tr("…")` (or `trf("… %s", x)` for a sentence with values; `n("…")` marks text that is shown later
through `tr`), and add it to every file in `internal/ui/lang/`.
