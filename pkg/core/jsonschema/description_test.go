package jsonschema_test

import (
	"testing"

	jschema "github.com/invopop/jsonschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/updatecli/updatecli/pkg/core/jsonschema"
	"github.com/updatecli/updatecli/pkg/core/pipeline/action"
	"github.com/updatecli/updatecli/pkg/core/pipeline/autodiscovery"
	"github.com/updatecli/updatecli/pkg/core/pipeline/condition"
	"github.com/updatecli/updatecli/pkg/core/pipeline/scm"
	"github.com/updatecli/updatecli/pkg/core/pipeline/source"
	"github.com/updatecli/updatecli/pkg/core/pipeline/target"
	"github.com/updatecli/updatecli/pkg/plugins/resources/shell"
)

// TestDescriptionFromComments ensures the code comments of the manifest settings reach
// the schema. It lives in an external test package, as the types it reflects import
// the jsonschema package.
func TestDescriptionFromComments(t *testing.T) {
	comments, err := jsonschema.GetPackageComments("../../..")
	require.NoError(t, err)

	jsonschema.SetCommentMap(comments)

	property := func(schema *jschema.Schema, name string) *jschema.Schema {
		t.Helper()

		got, ok := schema.Properties.Get(name)
		require.True(t, ok, "property %q not found", name)

		return got
	}

	actionSchema := action.Config{}.JSONSchema().OneOf[0]
	conditionSchema := condition.Config{}.JSONSchema().OneOf[0]
	scmSchema := scm.Config{}.JSONSchema().OneOf[0]
	sourceSchema := source.Config{}.JSONSchema().OneOf[0]
	targetSchema := target.Config{}.JSONSchema().OneOf[0]
	changedIfSchema := shell.SpecChangedIf{}.JSONSchema().OneOf[0]

	crawlers := autodiscovery.CrawlersConfig{}.JSONSchema()
	argocdAuth := property(property(crawlers, "argocd"), "auths").AdditionalProperties
	fleetAuth := property(property(crawlers, "rancher/fleet"), "auths").AdditionalProperties
	githubCredentials := property(property(crawlers, "github/action"), "credentials").AdditionalProperties

	dataset := []struct {
		comment string
		schema  *jschema.Schema
	}{
		{"core/pipeline/action.Config.Title", property(actionSchema, "title")},
		{"core/pipeline/condition.Config.FailWhen", property(conditionSchema, "failwhen")},
		{"core/pipeline/scm.Config.Disabled", property(scmSchema, "disabled")},
		{"core/pipeline/source.Config.Purl", property(sourceSchema, "purl")},
		{"core/pipeline/target.Config", targetSchema},
		{"core/pipeline/target.Config.SourceID", property(targetSchema, "sourceid")},
		{"core/pipeline/resource.ResourceConfig.Kind", property(targetSchema, "kind")},
		{"plugins/resources/awsami.Spec", property(targetSchema, "spec")},
		{"plugins/resources/shell.SpecChangedIf.Kind", property(changedIfSchema, "kind")},
		{"plugins/autodiscovery/argocd.Auth.Token", property(argocdAuth, "token")},
		{"plugins/autodiscovery/fleet.Auth.Token", property(fleetAuth, "token")},
		{"plugins/autodiscovery/githubaction.GitProviderToken.Token", property(githubCredentials, "token")},
	}

	for _, data := range dataset {
		t.Run(data.comment, func(t *testing.T) {
			comment := comments["github.com/updatecli/updatecli/pkg/"+data.comment]
			require.NotEmpty(t, comment, "no comment found in the code")

			assert.Equal(t, comment, data.schema.Description)
		})
	}
}
