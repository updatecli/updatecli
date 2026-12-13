package awsami

import (
	"errors"
	"fmt"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/log"
	"github.com/updatecli/updatecli/pkg/plugins/resources/aws/client"
)

var (
	// ErrWrongSortByValue is returned if we use the wrong sortBy value
	ErrWrongSortByValue error = errors.New("wrong value for key 'sortBy'")
)

/*
"aws/ami" defines the specification for retrieving an AWS AMI ID.
It can be used as a "source" or a "condition".
*/
type Spec struct {
	client.Spec `yaml:",inline" mapstructure:",squash"`
	// "filters" defines the list of filters used to select AMIs.
	//
	// compatible:
	//   * source
	//   * condition
	//
	// remark:
	//   * at least one filter is required in a source.
	//   * in a condition, when no "image-id" filter is set, the source output is used as the "image-id" filter.
	//   * the accepted filter names are listed on
	//     https://docs.aws.amazon.com/AWSEC2/latest/APIReference/API_DescribeImages.html
	//
	// example:
	// ```
	//   filters:
	//     - name: "name"
	//       values: "ubuntu/images/hvm-ssd/ubuntu-jammy-22.04-amd64-server-*"
	//     - name: "architecture"
	//       values: "x86_64"
	// ```
	//
	Filters Filters `yaml:",omitempty"`
	// "dryrun" checks whether you have the required permissions for the action, without making the request.
	//
	// compatible:
	//   * source
	//   * condition
	//
	// default:
	//   false
	//
	DryRun bool `yaml:",omitempty"`
	// "sortby" defines the order of the AMIs found, the last one being returned.
	//
	// compatible:
	//   * source
	//   * condition
	//
	// remark:
	//   * accepted values are "creationdateasc" and "creationdatedesc", case insensitive.
	//   * when unset, the order returned by the AWS API is kept.
	//
	// example:
	//   * sortby: creationdateasc
	//
	SortBy string `yaml:",omitempty"`
}

// String return Spec information as a string
func (s *Spec) String() (output string) {
	output = output + "Region:\t" + s.Region
	output = output + "\nEndpoint:\t" + s.Endpoint
	output = output + fmt.Sprintf("\nFilters:\n  %s",
		strings.ReplaceAll(s.Filters.String(), "\n", "\n  "))
	return output
}

func getSortByAcceptedValues() []string {
	return []string{
		"creationdateasc",
		"creationdatedesc",
	}
}

// Validate ensure that configuration inject are correct
func (s *Spec) Validate() (errs []error) {
	if len(s.Region) == 0 {
		log.Printf("No region specified, falling back to %s\n", client.DefaultRegion)
		s.Region = client.DefaultRegion
	}

	if len(s.Endpoint) == 0 {
		s.Endpoint = fmt.Sprintf("https://ec2.%s.amazonaws.com", s.Region)
	}

	if len(s.SortBy) > 0 {
		found := false
		for _, acceptedValue := range getSortByAcceptedValues() {
			if strings.Compare(strings.ToLower(s.SortBy), strings.ToLower(acceptedValue)) == 0 {
				found = true
				// Ensure we use lowercase,
				s.SortBy = strings.ToLower(s.SortBy)
				break
			}
		}
		if !found {
			log.Printf("Invalid sortBy value %q", s.SortBy)
			log.Printf("Accepted values: %v", getSortByAcceptedValues())
			errs = append(errs, ErrWrongSortByValue)
		}
	}
	return errs
}
