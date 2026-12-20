# README

A scaffold bundle containing an Updatecli policy and default values/templates. Use this
bundle as a starting point for publishing a reusable Updatecli policy.

## REQUIREMENTS

- `updatecli` CLI installed (recommended: latest stable release).
- Access to an OCI registry (set the `OCI_REGISTRY` environment variable).
- Optional: `docker` (or another OCI client) for logging in and pushing bundles.

Before running, update these files to match your environment:
- `Policy.yaml` — policy metadata and `version`.
- `values.yaml` — default policy inputs.
- `updatecli.d/default.yaml` — pipeline configuration and SCM settings.

## QUICK USAGE

Show the policy (local):
```sh
updatecli manifest show --config updatecli.d --values values.yaml
```

Show the policy (registry):
```sh
updatecli manifest show $OCI_REGISTRY/<policy-name>:v1.0.0
```

Validate / dry-run (local):
```sh
updatecli diff --config updatecli.d --values values.yaml
```

Apply / enforce (local):
```sh
updatecli apply --config updatecli.d --values values.yaml
```

Notes:
- Any `--values` files specified at runtime override the defaults in this bundle.
- Replace `<policy-name>` and `v1.0.0` with your registry path and version.

## TANGLED

Set `scm.kind: tangled`, `scm.owner` (handle or DID), and `scm.repository` in
`values.yaml`. For Git pushes, authenticate with your SSH agent, or set one of
`scm.sshkeyenv` (a variable holding a private key) and `scm.sshkeypath`.
SSH host keys must be present in `known_hosts`; `scm.knot` selects the Git SSH
host, while optional `scm.apiurl` selects the HTTPS Bobbin index for repository
and branch/tag lookups. Neither setting replaces the bot's PDS credentials.

To open pull requests, also set `scm.pds` (your bot's HTTPS personal data server)
and export `UPDATECLI_TANGLED_APP_PASSWORD` as an app password for the bot
account. Set the bot handle or DID with `scm.username`, or export it as
`UPDATECLI_TANGLED_USERNAME`. The action uses the PDS and repository-scoped
service authorization, not the SSH key. Leave the default separate working
branch enabled for pull requests; a direct push to the target branch cannot
create a review. Restrict pushes to the bot's working branches to the bot:
their commit history is used to recover a missing review after a successful
push, and Git author metadata alone does not establish who pushed it.

Use `tangled/branch` and `tangled/tag` as sources to list repository refs from
Bobbin. Both accept `owner`, `repository`, optional `apiurl`, and a
`versionfilter` (default: latest). As conditions they test the source value,
or an explicit `branch` or `tag` respectively. These resources do not write
refs; unlike Git or forge branch/tag targets, they cannot create or delete
branches or tags.

## AUTHENTICATION

Authenticate with your OCI registry before publishing or pulling private bundles:
```sh
docker login "$OCI_REGISTRY"
```

`OCI_REGISTRY` can be any OCI-compliant registry (for example: Zot, Docker Hub, GitHub Container Registry).

## PUBLISH

Publish the bundle to an OCI registry (the `version` field in `Policy.yaml` controls the tag):
```sh
updatecli manifest push \
  --config updatecli.d \
  --values values.yaml \
  --policy Policy.yaml \
  --tag "$OCI_REGISTRY/<policy-name>" \
  .
```

After publishing, reference the bundle by tag:
```sh
updatecli manifest show "$OCI_REGISTRY/<policy-name>:v1.0.0"
```

## NEXT STEPS & LINKS

- Official docs: https://www.updatecli.io
- Compose docs (orchestrating multiple policies): https://www.updatecli.io/docs/core/compose/
- Sharing & reuse: https://www.updatecli.io/docs/core/shareandreuse/

## CONTRIBUTING

This README was generated from a template. Suggestions and issues are welcome:
https://github.com/updatecli/updatecli/issues