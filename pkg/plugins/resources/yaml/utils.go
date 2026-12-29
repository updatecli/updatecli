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

// nodeValue returns the value held by node as a string, or its yaml text when the
// node is not a scalar.
func nodeValue(node ast.Node) string {
	if value, err := decodeScalar(node); err == nil {
		return value
	}

	return node.String()
}

// decodeScalar decodes node into a string. A number is returned as written in the
// file, as decoding it would turn a version such as 1.10 into 1.1.
func decodeScalar(node ast.Node) (string, error) {
	if number := numberToken(node); number != nil {
		return number.Value, nil
	}

	var value string
	err := goyaml.NodeToValue(node, &value)

	return value, err
}

// numberToken returns the token of the number held by node, or nil if node holds
// anything else or has a tag, such as !!bool, that converts the number.
func numberToken(node ast.Node) *token.Token {
	switch n := node.(type) {
	case *ast.AnchorNode:
		return numberToken(n.Value)
	case *ast.TagNode:
		switch token.ReservedTagKeyword(n.Start.Value) {
		case token.IntegerTag, token.FloatTag, token.StringTag:
			return numberToken(n.Value)
		}
	case *ast.IntegerNode, *ast.FloatNode:
		return n.GetToken()
	}

	return nil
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
