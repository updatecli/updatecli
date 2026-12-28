package yaml

import (
	"testing"

	goyaml "github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSanitizeYamlPathKey(t *testing.T) {

	testData := []struct {
		key            string
		expectedResult string
	}{
		{key: `image\.tag`, expectedResult: `$.'image.tag'`},
		{key: `$.image\.tag`, expectedResult: `$.'image.tag'`},
		{key: `image\.`, expectedResult: `$.'image.'`},
		{key: `$.image\.`, expectedResult: `$.'image.'`},
		{key: `image*`, expectedResult: `$.image*`},
		{key: `image`, expectedResult: `$.image`},
		{key: `image.tag`, expectedResult: `$.image.tag`},
		{key: `image\`, expectedResult: `$.image\`},
		{key: `image\\`, expectedResult: `$.image\\`},
	}

	for _, tt := range testData {
		t.Run(tt.key, func(t *testing.T) {
			gotResult := sanitizeYamlPathKey(tt.key)

			assert.Equal(t, tt.expectedResult, gotResult)
		})
	}
}

func TestNodeValue(t *testing.T) {
	testData := []struct {
		value          string
		expectedResult string
	}{
		// Numbers keep the text of the file
		{value: `1.10`, expectedResult: `1.10`},
		{value: `1.0`, expectedResult: `1.0`},
		{value: `-1.50`, expectedResult: `-1.50`},
		{value: `1.10 # comment`, expectedResult: `1.10`},
		{value: `42`, expectedResult: `42`},
		{value: `010`, expectedResult: `010`},
		{value: `1_000`, expectedResult: `1_000`},
		{value: `&anchor 1.10`, expectedResult: `1.10`},
		{value: `!!str 1.10`, expectedResult: `1.10`},
		{value: `&anchor !!float 1.10`, expectedResult: `1.10`},
		{value: `!!str &anchor 1.10`, expectedResult: `1.10`},
		// Other tags convert the number
		{value: `!!bool 1`, expectedResult: `true`},
		{value: `!!null 1`, expectedResult: ``},
		// Other scalars are still decoded
		{value: `"1.10"`, expectedResult: `1.10`},
		{value: `'1.10'`, expectedResult: `1.10`},
		{value: `1.10.0`, expectedResult: `1.10.0`},
		{value: `&anchor "1.10"`, expectedResult: `1.10`},
		{value: `!!str "1.10"`, expectedResult: `1.10`},
		{value: `true`, expectedResult: `true`},
		{value: "|-\n  1.10", expectedResult: `1.10`},
	}

	for _, tt := range testData {
		t.Run(tt.value, func(t *testing.T) {
			file, err := parser.ParseBytes([]byte("key: "+tt.value+"\n"), 0)
			require.NoError(t, err)

			path, err := goyaml.PathString("$.key")
			require.NoError(t, err)

			node, err := path.FilterNode(file.Docs[0].Body)
			require.NoError(t, err)

			assert.Equal(t, tt.expectedResult, nodeValue(node))
		})
	}
}
