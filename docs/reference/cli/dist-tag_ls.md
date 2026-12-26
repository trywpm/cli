# wpm dist-tag ls

<!-- prettier-ignore-start -->
<!---MARKER_GEN_START-->
List the dist tags of a package

### Aliases

`wpm dist-tag ls`, `wpm dist-tag list`


<!---MARKER_GEN_END-->
<!-- prettier-ignore-end -->

## Description

List every distribution tag of a package and the version each one points at,
sorted by tag name.

You do not need to be logged in to list the tags of a public package. For a
private package, log in (`wpm auth login`) or set `WPM_TOKEN` with an account
that can view it. Otherwise the registry answers `not found`, the same as for a
package that does not exist.

## Examples

### List the tags of a package

```console
$ wpm dist-tag ls acme-blocks
beta: 2.0.0-beta.1
latest: 1.4.0
```
