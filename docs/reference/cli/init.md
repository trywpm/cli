# wpm init

<!-- prettier-ignore-start -->
<!---MARKER_GEN_START-->
Initialize a new WordPress package or init wpm in existing project

### Options

| Name          | Type     | Default | Description                           |
|:--------------|:---------|:--------|:--------------------------------------|
| `--existing`  | `bool`   |         | Init wpm.json for an existing project |
| `--license`   | `string` |         | Package license                       |
| `--name`      | `string` |         | Package name                          |
| `--type`      | `string` |         | Package type (plugin, theme)          |
| `--version`   | `string` |         | Semver-compliant version              |
| `-y`, `--yes` | `bool`   |         | Skip prompts and use default values   |


<!---MARKER_GEN_END-->
<!-- prettier-ignore-end -->

## Description

Create a `wpm.json` file in the current directory.

`wpm init` is the first command you run when adopting wpm in a project. It has
two modes:

- **New project** (default): walks you through creating a fresh `wpm.json` from
  scratch, either interactively or non-interactively with `-y`.
- **Existing project** (`--existing`): reads metadata out of an existing
  plugin's PHP headers, theme's `style.css`, and `readme.txt`, then writes a
  `wpm.json` that already reflects what the project declares about itself.

In both modes, `--name`, `--version`, `--license` and `--type` override the
fields they are named after. An invalid flag is an error; it is never replaced
with a default or with a value found in the project. When the new project mode
prompts, the flags set the defaults of the prompts.

### New project mode

This is the default. It refuses to overwrite an existing `wpm.json` and exits
with an error if it finds one in the current directory.

When stdout is a terminal and `-y` is not set, wpm prompts for four fields in
order:

```console
$ wpm init
package name (my-plugin):
version (1.0.0):
license (GPL-2.0-or-later):
type (plugin):
```

Press enter on any prompt to accept the default shown in parentheses. The
default for `package name` is the current directory's name. Invalid input is
rejected and the prompt repeats.

When stdout is not a terminal (a pipe, a CI job, a subprocess), `-y` is forced
automatically so the command can run without interaction.

| Field   | Default                |
| :------ | :--------------------- |
| name    | current directory name |
| version | `1.0.0`                |
| license | `GPL-2.0-or-later`     |
| type    | `plugin` (prompt only) |

<!-- prettier-ignore -->
> [!NOTE]
> When you run `wpm init -y` without `--type`, the `type` field is left
> empty. The command succeeds, but you will need to set `type` manually before
> publishing. Prefer `wpm init -y --type plugin` (or `theme`) when scripting.

### Existing project mode (`--existing`)

Use this when you're adopting wpm in a plugin or theme that already exists. The
command is idempotent: if `wpm.json` is already present, it prints a notice and
exits cleanly.

Detection rules:

- If the current directory has a `style.css` with a `Theme Name` header, the
  type is `theme`. Otherwise it is `plugin`.
- For `theme`: headers are parsed from `style.css`.
- For `plugin`: the main file is the `.php` file in the current directory that
  has a `Plugin Name` header. If several do, the one named after the package
  wins (`my-plugin.php` for `my-plugin`), otherwise the first in alphabetical
  order. The chosen file is printed.
- If a `readme.txt` is present (the WordPress.org readme format), its metadata
  is parsed and merged in. Without one, a `readme.md` is used the same way if it
  has WordPress.org readme headers such as `Contributors` or `Tags`.
- Only regular files are read. Symbolic links, named pipes and devices are
  treated as if they were missing, with a warning for `readme.txt` and
  `style.css`. A `readme.md` of any kind is never replaced.
- File headers are read exactly as WordPress reads them: from the first 8 KiB of
  the file, by their exact name in upper or lower case, and one line per header.
  Misspelled names, phpDoc tags such as `@author` and the further lines of a
  wrapped description are ignored.
- Readmes are read up to 512 KiB. Anything after that is ignored and is also
  missing from the converted `readme.md`.

Fields populated from the project sources, in order of preference:

| wpm.json field             | Source                                                                   |
| :------------------------- | :----------------------------------------------------------------------- |
| `name`                     | `--name`, current directory name                                         |
| `type`                     | `--type`, auto-detected                                                  |
| `version`                  | `--version`, header `Version`                                            |
| `description` of a plugin  | readme short description, header `Description`                           |
| `description` of a theme   | header `Description`, readme short description                           |
| `license`                  | `--license`, readme `License`, header `License`                          |
| `homepage`                 | header `Plugin URI` or `Theme URI` (must be http/https)                  |
| `author`                   | header `Author`, without markup and `<e-mail>` or `<URL>` parts          |
| `tags`                     | readme `Tags`, header `Tags`                                             |
| `requires.wp`, lower bound | header `Requires at least`, readme `Requires at least`                   |
| `requires.wp`, upper bound | readme `Tested up to`, then that of `style.css` (themes only)            |
| `requires.php`             | header `Requires PHP`, readme `Requires PHP`                             |
| `dependencies` of a plugin | header `Requires Plugins` (each resolved to its latest registry version) |
| `dependencies` of a theme  | header `Template`, the parent of a child theme (resolved the same way)   |

If a `readme.txt` exists but no `readme.md`, wpm also converts the
WordPress.org-flavored `readme.txt` into a Markdown `readme.md` next to it. The
result can contain raw HTML from the package and is not sanitized, so sanitize
it before you show it on a web page.

Constraints applied automatically:

- `tags` are trimmed to a maximum of 5, each 2 to 64 bytes, deduplicated, and
  sorted.
- `author` is dropped if it falls outside 2 to 164 bytes.
- `description` needs at least two words, or one word with a letter outside of
  ASCII, because scripts such as Japanese do not separate words. A heading or a
  line of dashes does not count, and the next source is used instead.
- `description` is trimmed to at most 512 bytes, preferring to cut at the end of
  a sentence. A description cut elsewhere ends in `…`.
- `license` from a file is skipped if it falls outside 3 to 100 bytes.
- `dependencies` are the first 16 valid slugs in `Requires Plugins`, without the
  package itself. A slug written with capitals, such as `WooCommerce`, is read
  in lowercase. A warning lists any further ones. Those the registry does not
  have as a plugin, or that have no usable `latest` version, are dropped. A
  lookup that fails for another reason is dropped with a warning.
- A child theme depends on its parent, the slug in the `Template` header of
  `style.css`, under the same rules: the registry must have a theme of that
  name.
- `requires.wp` becomes `>=X`, and `>=X <=Y` when `Tested up to` is higher than
  `Requires at least`. `Y` is cut to major and minor version: a package tested
  up to 7.1.5 gets `<=7.1`, which includes every 7.1.x release.
- `requires.php` becomes `>=X`.
- Only the version number is read from the WordPress and PHP headers, so `v6.0`,
  `WordPress 6.0`, `6.0+`, and `6.0 or higher` all become `>=6.0`. A value with
  other text before the number is ignored, and so is the version of the other
  product: `Requires at least: PHP 7.4` sets no WordPress requirement.
- The `Version` header is read the way WordPress reads it and written as strict
  SemVer:
  - A leading `v` or `V` and leading zeros are removed, and a missing number is
    `0`: `v1.2` becomes `1.2.0`.
  - Semver has three numbers. Further ones become build metadata: `4.6.5.2`
    becomes `4.6.5+2`, which wpm treats as newer than `4.6.5`.
  - `alpha` or `a`, `beta` or `b`, and `rc` or `RC` mark a pre-release: `1.2b3`
    becomes `1.2.0-beta.3`.
  - Any other version is an error, for example `1.2-dev`, `1.2.3.4-rc` or
    `1.2 beta`. Pass `--version` for those.

Any value from a file that still fails validation (invalid characters or
malformed values) is dropped so the generated `wpm.json` is always valid.

If no version can be extracted and `--version` is not provided, the command
errors. Pass `--version` to recover.

### Field validation rules

Both modes validate `name`, `version`, `type`, and `license` before writing
`wpm.json`, except for a `type` left empty as described above. `--version` must
be strict SemVer in both modes (`X.Y.Z`, no `v` prefix); the `Version` header of
an existing project may also be a WordPress form such as `1.2` or `4.6.5.2`, as
described above. The full schema and its rules live in
[`wpm.json` reference](/fundamentals/wpm-json).

### Troubleshooting

- `wpm.json already exists in <dir>`: you ran the default (new) mode in a
  directory that already has a config. Delete the file first if you want to
  start over or to re-derive metadata with `--existing`.
- `failed to read the theme headers in style.css`: you passed `--type theme` but
  the directory has no `style.css`, or it is not a regular file. Pass
  `--version` to skip header extraction, or run the command from the theme's
  root.
- `failed to identify main plugin file`: no `.php` file in the directory has a
  valid `Plugin Name` header. Pass `--version` to override, or add the standard
  WordPress plugin headers to your main file.
- `unable to determine version; please specify it with --version`: the command
  could not extract a version and you did not supply one. Pass `--version 1.0.0`
  (or whatever your project's version is).
- `must consist of lowercase alphanumeric characters separated by hyphens`:
  package names cannot contain uppercase letters, spaces, or underscores. Rename
  with `--name my-package`.
- `failed to read readme`: `readme.txt` exists but cannot be opened. Fix its
  permissions, or remove it. A `readme.md` that cannot be read is ignored.

## Examples

### Scaffold a new package with defaults

```console
$ wpm init -y --type plugin
config created at /work/awesome-plugin/wpm.json
```

### Walk through the interactive prompts

```console
$ wpm init
package name (awesome-plugin): awesome-plugin
version (1.0.0): 1.2.0
license (GPL-2.0-or-later): MIT
type (plugin): plugin
config created at /work/awesome-plugin/wpm.json
```

### Adopt wpm in an existing plugin

```console
$ wpm init --existing
using package type: plugin
main plugin file found: /work/awesome-plugin/awesome-plugin.php
readme.md created from readme.txt
wpm.json created at /work/awesome-plugin/wpm.json
```

### Adopt wpm in an existing theme with overrides

```console
$ wpm init --existing --name corporate-theme --version 2.0.0 --license MIT
using package type: theme
wpm.json created at /work/corporate-theme/wpm.json
```

### Re-run `--existing` when wpm.json already exists

```console
$ wpm init --existing
wpm.json already exists at /work/awesome-plugin/wpm.json, skipping init.
```
