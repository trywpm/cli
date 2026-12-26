# wpm dist-tag rm

<!-- prettier-ignore-start -->
<!---MARKER_GEN_START-->
Remove a dist tag from a package

### Aliases

`wpm dist-tag rm`, `wpm dist-tag remove`


<!---MARKER_GEN_END-->
<!-- prettier-ignore-end -->

## Description

Remove a distribution tag from a package. Only the tag goes away: the version it
pointed at stays published and can still be installed by its exact version.

The `latest` tag cannot be removed, because `wpm install <pkg>` resolves through
it. To change what it points at, use [`wpm dist-tag add`](dist-tag_add.md) with
another version.

You must be logged in (`wpm auth login`) with a token that has the package
`edit` scope, and have write access to the package. The registry answers
`not found` when the tag or the package does not exist, and also when you have
no access to the package.

## Examples

### Remove a pre-release tag

```console
$ wpm dist-tag rm acme-blocks beta
-beta: acme-blocks
```
