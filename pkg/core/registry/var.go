package registry

const (
	// PolicyArtifactType is the artifact type of the Updatecli policies.
	PolicyArtifactType string = "application/io.updatecli.policy.alpha"
	// PolicyChangelogAnnotation is the manifest annotation holding the URL of a policy changelog.
	PolicyChangelogAnnotation string = "io.updatecli.policy.changelog"
	// LegacyPolicyChangelogAnnotation is the changelog annotation of the policies published
	// before PolicyChangelogAnnotation. It isn't an OCI pre-defined annotation, so it is only read.
	LegacyPolicyChangelogAnnotation string = "org.opencontainers.image.changelog"
)

var (
	// updatecliManifestMediaType is the OCI media type for updatecli manifests.
	updatecliManifestMediaType string = "application/io.updatecli.policy.manifest.alpha"
	// updatecliValueMediaType is the OCI media type for updatecli value file.
	updatecliValueMediaType string = "application/io.updatecli.policy.value.alpha"
	// updatecliSecretMediaType is the OCI media type for updatecli secret file.
	updatecliSecretMediaType string = "application/io.updatecli.policy.secret.alpha"
	// updatecliAssetMediaType is the OCI media type for updatecli asset file.
	updatecliAssetMediaType string = "application/io.updatecli.policy.asset.alpha"
	// sourceDateEpochEnv is the environment variable holding the creation time of a policy,
	// in seconds since the Unix epoch.
	sourceDateEpochEnv string = "SOURCE_DATE_EPOCH"
	// ociLatestTag is the default tag for updatecli OCI images.
	ociLatestTag string = "latest"
)
