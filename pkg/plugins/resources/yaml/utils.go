package yaml

import (
	"strings"

	goyaml "github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/token"
	"github.com/updatecli/updatecli/pkg/core/log"
)

/*
sanitizeYamlPathKey is a helper function to migrate the deprecated yaml key
to the new syntax. We start by displaying a warning message, and the next step,
will be to return an error.
*/
func sanitizeYamlPathKey(key string) string {

	elements := []string{}
	tmpElements := strings.Split(key, `.`)

	quoted := false
	for i, elem := range tmpElements {
		switch quoted {
		case true:
			if strings.HasSuffix(elem, `\`) {
				elements = append(elements, strings.TrimSuffix(elem, `\`))
			} else {
				elements = append(elements, elem+`'`)
				quoted = false
			}

		case false:
			if strings.HasSuffix(elem, `\`) && i < len(tmpElements)-1 {
				elements = append(elements, "'"+strings.TrimSuffix(elem, `\`))
				quoted = true
			} else {
				elements = append(elements, elem)
			}
		}
	}

	sanitizedKey := strings.Join(elements, ".")
	if !strings.HasPrefix(sanitizedKey, "$.") {
		sanitizedKey = "$." + sanitizedKey
	}

	if sanitizedKey != key {
		log.Warningf("current yaml key is %q and should be updated to %q", key, sanitizedKey)
	}

	return sanitizedKey

}

// nodeValue returns the value held by node as a string. A number is returned as
// written in the file, as decoding it would turn a version such as 1.10 into 1.1.
func nodeValue(node ast.Node) string {
	scalar := node
	if anchor, ok := scalar.(*ast.AnchorNode); ok {
		scalar = anchor.Value
	}
	if tag, ok := scalar.(*ast.TagNode); ok {
		scalar = tag.Value
	}

	switch scalar.(type) {
	case *ast.IntegerNode, *ast.FloatNode:
		return scalar.GetToken().Value
	}

	var value string

	if err := goyaml.NodeToValue(node, &value); err == nil {
		return value
	}

	return node.String()
}

// setNodeComment attaches comment as a trailing comment of node.
func setNodeComment(node ast.Node, comment string) error {
	commentGroup := &ast.CommentGroupNode{
		Comments: []*ast.CommentNode{
			{
				Token: &token.Token{
					Type: token.CommentType,
					// Add a space before the comment
					Value: " " + comment,
				},
			},
		},
	}

	return node.SetComment(commentGroup)
}
