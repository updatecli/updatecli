package redact

import "testing"

func TestURL(t *testing.T) {
	testdata := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "invalid URL",
			input:    "https://user:",
			expected: "https://user:",
		},
		{
			name:     "redact user and password from an invalid URL",
			input:    "https://bot:s3cret@gitea.example/%zz",
			expected: "https://****:****@gitea.example/%zz",
		},
		{
			name:     "redact a password with an unescaped slash from an invalid URL",
			input:    "https://bot:s3/cret@gitea.example/%zz",
			expected: "https://****:****@gitea.example/%zz",
		},
		{
			name:     "redact credentials before a scheme delimiter in the query of an invalid URL",
			input:    "_bot:s3cret@gitea.example/%zz?next=https://example.com",
			expected: "****:****@gitea.example/%zz?next=https://example.com",
		},
		{
			name:     "mask a secret query value after an @ in the query of an invalid URL",
			input:    "https://example.com/%zz?email=a@b.example&token=abc#top",
			expected: "https://****:****@b.example&token=****#top",
		},
		{
			name:     "redact a password with an unescaped question mark from an invalid URL",
			input:    "https://bot:s3?cret@gitea.example/%zz",
			expected: "https://****:****@gitea.example/%zz",
		},
		{
			name:     "mask secret query values and keep the others in order",
			input:    "https://example.com/api?package=foo&access_token=abc&Private-Token=x&PRIVATE_TOKEN=def&b=2",
			expected: "https://example.com/api?package=foo&access_token=****&Private-Token=x&PRIVATE_TOKEN=****&b=2",
		},
		{
			name:     "mask an escaped secret query parameter name",
			input:    "https://example.com/?api%5Fkey=abc",
			expected: "https://example.com/?api%5Fkey=****",
		},
		{
			name:     "mask a signed URL",
			input:    "https://bucket.s3.example.com/file?X-Amz-Credential=id&X-Amz-Signature=sig&X-Amz-Expires=60",
			expected: "https://bucket.s3.example.com/file?X-Amz-Credential=****&X-Amz-Signature=****&X-Amz-Expires=60",
		},
		{
			name:     "mask a secret query value in an invalid URL",
			input:    "https://example.com/%zz?token=abc&page=2#top",
			expected: "https://example.com/%zz?token=****&page=2#top",
		},
		{
			name:     "redact user and password from a valid URL",
			input:    "https://user:password@example.com",
			expected: "https://****:****@example.com",
		},
		{
			name:     "nothing to redact from a valid URL",
			input:    "https://example.com",
			expected: "https://example.com",
		},
		{
			name:     "nothing to redact from a valid URL",
			input:    "example.com",
			expected: "example.com",
		},
		{
			name:     "nothing to redact from a valid URL",
			input:    "tfr://example.com",
			expected: "tfr://example.com",
		},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			got := URL(tt.input)
			if got != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, got)
			}
		})
	}
}
