package eksami

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/updatecli/updatecli/pkg/core/log"
)

// image holds the attributes AWS publishes for an EKS optimized AMI release.
type image struct {
	ImageID        string `json:"image_id"`
	ImageName      string `json:"image_name"`
	ReleaseVersion string `json:"release_version"`
}

func (i image) get(output string) string {
	switch output {
	case outputImageName:
		return i.ImageName
	case outputReleaseVersion:
		return i.ReleaseVersion
	default:
		return i.ImageID
	}
}

// parameterPath returns the SSM path holding one parameter per published AMI release,
// plus "recommended".
func (e *EKSAMI) parameterPath() string {
	return path.Join("/aws/service/eks/optimized-ami", e.Spec.KubernetesVersion, "amazon-linux-2023", e.Spec.Architecture, e.Spec.Variant)
}

// description identifies the AMI family in messages.
func (e *EKSAMI) description() string {
	return fmt.Sprintf("Kubernetes %s (amazon-linux-2023 %s %s) in region %s",
		e.Spec.KubernetesVersion, e.Spec.Architecture, e.Spec.Variant, e.Spec.Region)
}

// recommended returns the AMI release AWS recommends.
func (e *EKSAMI) recommended(ctx context.Context) (image, error) {
	apiClient, err := e.ssmClient(ctx)
	if err != nil {
		return image{}, err
	}

	name := path.Join(e.parameterPath(), "recommended")
	out, err := apiClient.GetParameter(ctx, &ssm.GetParameterInput{Name: aws.String(name)})
	if err != nil {
		var notFound *types.ParameterNotFound
		if errors.As(err, &notFound) {
			return image{}, fmt.Errorf("no EKS optimized AMI found for %s", e.description())
		}
		return image{}, fmt.Errorf("getting recommended EKS optimized AMI for %s: %w", e.description(), err)
	}

	return parseImage(out.Parameter)
}

// images returns every published AMI release, the recommended one included.
// Parameters that do not describe an AMI are skipped, so one unexpected entry
// under the path does not break every lookup.
func (e *EKSAMI) images(ctx context.Context) ([]image, error) {
	apiClient, err := e.ssmClient(ctx)
	if err != nil {
		return nil, err
	}

	var images []image
	paginator := ssm.NewGetParametersByPathPaginator(apiClient, &ssm.GetParametersByPathInput{
		Path: aws.String(e.parameterPath()),
	}, func(o *ssm.GetParametersByPathPaginatorOptions) {
		// Stop rather than loop forever if the endpoint keeps returning the same token.
		o.StopOnDuplicateToken = true
	})
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("listing EKS optimized AMIs for %s: %w", e.description(), err)
		}
		for i := range page.Parameters {
			img, err := parseImage(&page.Parameters[i])
			if err != nil {
				log.Warningf("skipping SSM parameter: %s", err)
				continue
			}
			images = append(images, img)
		}
	}

	if len(images) == 0 {
		return nil, fmt.Errorf("no EKS optimized AMI found for %s", e.description())
	}

	return images, nil
}

func parseImage(p *types.Parameter) (image, error) {
	var img image
	if err := json.Unmarshal([]byte(aws.ToString(p.Value)), &img); err != nil {
		return image{}, fmt.Errorf("parsing SSM parameter %s: %w", aws.ToString(p.Name), err)
	}
	if img.ImageID == "" {
		return image{}, fmt.Errorf("parsing SSM parameter %s: no image_id", aws.ToString(p.Name))
	}
	return img, nil
}
