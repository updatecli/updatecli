# Releasing Updatecli

You need maintainer rights on `updatecli/updatecli` and `updatecli/updatecli-action` to do this. Pushing a tag skips the tag-creation ruleset. Git reports "Bypassed rule violations" when you push; that is expected.

## 1. Tag and push

release-drafter keeps a draft release named `v<VERSION> 🌈` with the notes for the next version. Save its notes, then tag the tip of `main` with a signed tag that carries them:

```sh
git fetch origin main --tags
gh release view v<VERSION> --json body --jq .body > notes.md
{ printf 'Release v<VERSION>\n\n'; cat notes.md; } > tag-message.txt
git tag -s v<VERSION> origin/main -F tag-message.txt
git push origin tag v<VERSION>
```

Use the remote that points to `updatecli/updatecli`. Git's default cleanup strips the `## …` headings from the tag message, as in earlier tags.

A tag like `v<VERSION>-rc.1` runs the Release Candidate workflow instead and publishes a pre-release.

## 2. Copy the release notes

The Release workflow runs GoReleaser, which publishes a new release with an empty body. The release-drafter draft stays behind as a separate release with the same tag. Copy its notes into the published release, then delete the draft:

```sh
published=$(gh api repos/updatecli/updatecli/releases/tags/v<VERSION> --jq .id)
draft=$(gh api repos/updatecli/updatecli/releases --jq '.[] | select(.draft and .tag_name=="v<VERSION>") | .id')
gh api -X PATCH "repos/updatecli/updatecli/releases/$published" -F body=@notes.md
gh api -X DELETE "repos/updatecli/updatecli/releases/$draft"
```

Releases are immutable, but that only locks the tag and the assets. You can still edit the notes.

## 3. Check the downstream repositories

The Release workflow sends a dispatch to `updatecli/updatecli-action`, `updatecli/website` and `updatecli/charts`. updateclibot then opens pull requests that move them to the new version:

- `updatecli/updatecli-action`: "bump updatecli version to v<VERSION>", usually merged automatically.
- `updatecli/website`: a docs version bump and a GitHub Actions workflow update. Review and merge any that are still open.
- `updatecli/charts`: "Update updatecli docker image", usually merged and released automatically.

## 4. Release updatecli-action

Publish the release-drafter draft in `updatecli/updatecli-action` once the version bump is merged. Run each command on its own: the API rejects `--latest` in the same call that removes the draft or pre-release flag.

```sh
gh release edit v<ACTION_VERSION> -R updatecli/updatecli-action --draft=false
gh release edit v<ACTION_VERSION> -R updatecli/updatecli-action --prerelease=false
gh release edit v<ACTION_VERSION> -R updatecli/updatecli-action --latest
gh release list -R updatecli/updatecli-action --limit 2
```

The draft can carry the pre-release flag, which stops it from becoming Latest. Check that the new version is listed as Latest.

## 5. Check Udash

The [Udash dashboard](https://app.uda.sh/updatecli/scm/dashboard?filter=eyJkYXRlUmFuZ2UiOlswLDI0XSwic2VsZWN0ZWRMYWJlbHMiOlt7ImtleSI6InJlbGVhc2UiLCJ2YWx1ZSI6InVwZGF0ZWNsaSJ9XSwic2VsZWN0ZWRSZXN1bHRzIjpbXSwic2VsZWN0ZWRPcGVuQWN0aW9uIjpudWxsfQ) should be all green. The link filters on the `release=updatecli` label over a 24h window.
