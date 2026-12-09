package client

// DefaultRegion is the AWS region used when none is specified.
const DefaultRegion = "us-east-1"

// Spec defines the AWS connection settings shared by the aws/* resources.
type Spec struct {
	// "accesskey" defines the AWS access key used to authenticate.
	//
	// compatible:
	//   * source
	//   * condition
	//
	// remark:
	//   * it is only used when "secretkey" is also set.
	//   * when unset, the default AWS credential chain is used.
	//
	AccessKey string `yaml:",omitempty"`
	// "secretkey" defines the AWS secret key used to authenticate.
	//
	// compatible:
	//   * source
	//   * condition
	//
	// remark:
	//   * it is only used when "accesskey" is also set.
	//   * when unset, the default AWS credential chain is used.
	//
	SecretKey string `yaml:",omitempty"`
	// "region" defines the AWS region to query.
	//
	// compatible:
	//   * source
	//   * condition
	//
	// default:
	//   us-east-1
	//
	// example:
	//   * region: eu-west-1
	//
	Region string `yaml:",omitempty"`
	// "endpoint" overrides the AWS service endpoint.
	//
	// compatible:
	//   * source
	//   * condition
	//
	// default:
	//   the regional endpoint of the AWS service.
	//
	Endpoint string `yaml:",omitempty"`
}

// Init fills in the defaults of unset fields.
func (s *Spec) Init() {
	if s.Region == "" {
		s.Region = DefaultRegion
	}
}
