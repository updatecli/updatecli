package yaml

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/updatecli/updatecli/pkg/core/log"

	"github.com/updatecli/updatecli/pkg/core/result"

	goyaml "github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
)

func (y Yaml) goYamlTarget(valueToWrite string, resultTarget *result.Target, dryRun bool) (notChanged int, ignoredFiles int, err error) {
	nodeToWrite, err := goyaml.ValueToNode(valueToWrite)
	if err != nil {
		return 0, ignoredFiles, fmt.Errorf("parsing value to write: %w", err)
	}

	if y.spec.Comment != "" {
		if err := setNodeComment(nodeToWrite, y.spec.Comment); err != nil {
			log.Errorf("error setting comment: %s", err)
		}
	}

	keys := y.spec.getKeys()

	resultTargetFilesMap := map[string]bool{}

	// Values replaced by the target, and values which were already up to date.
	var replaced, current []string

	for _, filePath := range slices.Sorted(maps.Keys(y.files)) {
		originFilePath := y.files[filePath].originalFilePath
		fileNotChanged := 0
		fileKeysProcessed := 0

		yamlFile, err := parser.ParseBytes([]byte(y.files[filePath].content), parser.ParseComments)
		if err != nil {
			return 0, ignoredFiles, fmt.Errorf("parsing yaml file: %w", err)
		}

		// A documentindex addressing no document of the file leaves the keys loop
		// below evaluating nothing at all, reporting neither a match nor a miss, so
		// the file would be silently ignored and the target would succeed without
		// having updated anything. The yamlpath engine and the source both report
		// this as a missing key.
		if y.spec.DocumentIndex != nil && (*y.spec.DocumentIndex < 0 || *y.spec.DocumentIndex >= len(yamlFile.Docs)) {
			if y.spec.SearchPattern {
				log.Debugf("ignoring file %q as it holds %d document(s) and documentindex is %d", originFilePath, len(yamlFile.Docs), *y.spec.DocumentIndex)
				ignoredFiles++
				continue
			}

			return 0, ignoredFiles, fmt.Errorf("documentindex %d addresses no document of file %q, which holds %d document(s)", *y.spec.DocumentIndex, originFilePath, len(yamlFile.Docs))
		}

		// Process each key for this file
		for _, key := range keys {
			urlPath, err := goyaml.PathString(key)
			if err != nil {
				return 0, ignoredFiles, fmt.Errorf("crafting yamlpath query for key %q: %w", key, err)
			}

			keyNotFound := []string{}
			errMsg := []string{}
			// keyProcessed reports whether the key was resolved, or created, in at
			// least one of the evaluated documents.
			keyProcessed := false
			keyChanged := false

			for index, doc := range yamlFile.Docs {
				if y.spec.DocumentIndex != nil {
					if index != *y.spec.DocumentIndex {
						continue
					}
				}

				// goccy reports a missing key as a nil node rather than an error,
				// but reports an intermediate null value ("key:") as an invalid
				// query. Both mean the key is absent, so when we are allowed to
				// create it we let our own walker decide rather than FilterNode.
				node, filterErr := urlPath.FilterNode(doc.Body)

				// A key selecting several nodes ("$.agents[*].tag", "$..tag")
				// resolves to a detached wrapper holding one entry per selected
				// position, so a non-nil node is not by itself proof that the key
				// exists anywhere. Unwrap it before deciding what to do.
				var matched []ast.Node
				var missing int
				if filterErr == nil {
					matched, missing, err = matchedNodes(node, key)
					if err != nil {
						return 0, ignoredFiles, err
					}
				}

				switch {
				// goccy's selector replacement only rewrites the positions that
				// already hold the key, and createmissingkey cannot create the
				// others either, so a partial match would quietly write less than
				// the manifest asks for. spec.searchpattern asks for that
				// tolerance explicitly, so it updates what it found instead.
				case filterErr == nil && len(matched) > 0 && missing > 0 && !y.spec.SearchPattern:
					errMsg = append(errMsg, fmt.Sprintf("key %q from file %q is missing from %d of the %d nodes it selects in document index %d", key, originFilePath, missing, missing+len(matched), index))

				// A null value is an existing node that holds nothing, so when we
				// may create the key we overwrite it instead of updating it.
				case filterErr == nil && len(matched) > 0 && (!y.spec.CreateMissingKey || !isNullNode(node)):
					if missing > 0 {
						log.Debugf("key %q from file %q is missing from %d of the %d nodes it selects in document %d, updating the %d nodes holding it", key, originFilePath, missing, missing+len(matched), index, len(matched))
					}

					oldValues, changed, err := y.updateNode(yamlFile, index, doc, urlPath, matched, key, valueToWrite, nodeToWrite, resultTarget, originFilePath, dryRun)
					if err != nil {
						return 0, ignoredFiles, err
					}
					if changed {
						replaced = append(replaced, oldValues...)
					} else {
						current = append(current, oldValues...)
					}
					keyProcessed = true
					keyChanged = keyChanged || changed

				case y.spec.CreateMissingKey:
					changed, err := y.createKey(doc, key, valueToWrite, resultTarget, originFilePath, dryRun)
					if err != nil {
						return 0, ignoredFiles, err
					}
					keyProcessed = true
					keyChanged = keyChanged || changed

				case filterErr != nil:
					errMsg = append(errMsg, fmt.Sprintf("searching for key %q in document index %d: %s", key, index, filterErr.Error()))

				case y.spec.SearchPattern:
					// If search pattern is true then we don't want to return an error
					// as we are probably trying to identify a file matching the key
					log.Debugf("ignoring key %q from file %q in document %d as it does not exist", key, originFilePath, index)

				default:
					keyNotFound = append(keyNotFound, fmt.Sprintf("couldn't find key %q from file %q in document %d", key, originFilePath, index))
				}
			}

			if len(errMsg) > 0 {
				return 0, ignoredFiles, fmt.Errorf("errors occurred:\n%s", strings.Join(errMsg, "\n"))
			}

			if len(keyNotFound) > 0 {
				for _, msg := range keyNotFound {
					log.Errorln(msg)
				}
				return 0, ignoredFiles, fmt.Errorf("key not found from file %q", originFilePath)
			}

			if !keyProcessed {
				continue
			}

			fileKeysProcessed++

			if !keyChanged {
				fileNotChanged++
				continue
			}

			if _, ok := resultTargetFilesMap[filePath]; !ok {
				resultTarget.Files = append(resultTarget.Files, y.files[filePath].filePath)
				resultTargetFilesMap[filePath] = true
			}

			resultTarget.Changed = true
			resultTarget.Result = result.ATTENTION
		}

		// If no keys were processed for this file (all were ignored), count as ignored
		if fileKeysProcessed == 0 {
			ignoredFiles++
			continue
		}

		// If all processed keys in this file were unchanged, count as not changed
		if fileNotChanged == fileKeysProcessed {
			notChanged++
		}

		// Update file content
		f := y.files[filePath]
		f.content = yamlFile.String()
		y.files[filePath] = f

		if !dryRun {
			newFile, err := os.Create(y.files[filePath].filePath)
			if err != nil {
				return 0, ignoredFiles, fmt.Errorf("creating file %q: %w", originFilePath, err)
			}
			defer newFile.Close()

			err = y.contentRetriever.WriteToFile(
				y.files[filePath].content,
				y.files[filePath].filePath)
			if err != nil {
				return 0, ignoredFiles, fmt.Errorf("saving file %q: %w", originFilePath, err)
			}
		}
	}

	if len(replaced) == 0 {
		replaced = current
	}
	resultTarget.Information = joinDistinct(replaced)

	return notChanged, ignoredFiles, nil
}

// createKey inserts a key that does not exist yet in doc. When the target also
// appends to an array, the key is created holding the value as its sole entry.
func (y Yaml) createKey(doc *ast.DocumentNode, key, valueToWrite string, resultTarget *result.Target, originFilePath string, dryRun bool) (bool, error) {
	elements, err := splitYamlPathKey(key)
	if err != nil {
		return false, fmt.Errorf("cannot create key %q: %w", key, err)
	}

	var leafValue interface{} = valueToWrite
	if y.spec.AppendToArray {
		leafValue = []interface{}{valueToWrite}
	}

	leaf, err := createMissingKey(doc, key, elements, leafValue)
	if err != nil {
		return false, err
	}

	if y.spec.Comment != "" {
		if y.spec.AppendToArray {
			// The comment belongs to the sole entry of the created sequence.
			if sequence, ok := leaf.(*ast.SequenceNode); ok && len(sequence.Values) == 1 {
				leaf = sequence.Values[0]
			}
		}
		if err := setNodeComment(leaf, y.spec.Comment); err != nil {
			log.Errorf("error setting comment: %s", err)
		}
	}

	resultTarget.Description = fmt.Sprintf("%s\nkey %q%screated in file %q with value %q",
		resultTarget.Description,
		key,
		shouldMessage(dryRun),
		originFilePath,
		valueToWrite)

	return true, nil
}

// updateNode either appends to the sequences addressed by key, or replaces the value
// of the nodes it addresses. matched holds every node the key selected, which is more
// than one for a wildcard or a recursive selector. It returns the values they
// held, except when appending, and whether the document was modified.
func (y Yaml) updateNode(yamlFile *ast.File, index int, doc *ast.DocumentNode, urlPath *goyaml.Path, matched []ast.Node, key, valueToWrite string, nodeToWrite ast.Node, resultTarget *result.Target, originFilePath string, dryRun bool) ([]string, bool, error) {
	if y.spec.AppendToArray {
		sequences, err := appendTargetSequences(matched, key, originFilePath)
		if err != nil {
			return nil, false, err
		}

		appended := false
		for _, sequence := range sequences {
			sequenceAppended, err := appendToSequence(sequence, valueToWrite, y.spec.Comment)
			if err != nil {
				return nil, false, fmt.Errorf("appending to key %q from file %q: %w", key, originFilePath, err)
			}
			appended = appended || sequenceAppended
		}

		if !appended {
			resultTarget.Description = fmt.Sprintf("%s\nkey %q already contains %q, from file %q",
				resultTarget.Description,
				key,
				valueToWrite,
				originFilePath)
			return nil, false, nil
		}

		resultTarget.Description = fmt.Sprintf("%s\nvalue %q%sappended to key %q, in file %q",
			resultTarget.Description,
			valueToWrite,
			shouldMessage(dryRun),
			key,
			originFilePath)

		return nil, true, nil
	}

	oldValues := matchedValues(matched, aliasValues(doc))

	// Every selected node must already hold the value for the target to be a no-op,
	// as ReplaceWithNode rewrites all of them at once.
	if alreadySet(matched, valueToWrite) {
		resultTarget.Description = fmt.Sprintf("%s\nkey %q already set to %q, from file %q",
			resultTarget.Description,
			key,
			valueToWrite,
			originFilePath)
		return oldValues, false, nil
	}

	tmpYAMLFile := ast.File{
		Name: yamlFile.Name,
	}
	tmpYAMLFile.Docs = append(tmpYAMLFile.Docs, doc)
	if err := urlPath.ReplaceWithNode(&tmpYAMLFile, nodeToWrite); err != nil {
		return nil, false, fmt.Errorf("replacing yaml key %q: %w", key, err)
	}
	yamlFile.Docs[index].Body = tmpYAMLFile.Docs[0].Body

	resultTarget.Description = fmt.Sprintf("%s\nkey %q%supdated from %q to %q, in file %q",
		resultTarget.Description,
		key,
		shouldMessage(dryRun),
		joinDistinct(oldValues),
		valueToWrite,
		originFilePath)

	return oldValues, true, nil
}

// shouldMessage crafts the message fragment depending on whether Updatecli runs in
// dry run mode or not.
func shouldMessage(dryRun bool) string {
	if dryRun {
		return " should be "
	}
	return " "
}

// matchedValues returns the value held by each matched node.
func matchedValues(matched []ast.Node, aliases map[*ast.AliasNode]ast.Node) []string {
	values := make([]string, 0, len(matched))
	for _, node := range matched {
		values = append(values, scalarText(node, aliases))
	}
	return values
}

// joinDistinct lists each value once, so that a repeated value can still resolve as a
// single old revision.
func joinDistinct(values []string) string {
	var distinct []string
	for _, value := range values {
		if !slices.Contains(distinct, value) {
			distinct = append(distinct, value)
		}
	}
	return strings.Join(distinct, ", ")
}

// scalarText returns the value of a scalar without its quotes, anchor, tag or comment.
// Decoding numbers would alter versions such as 1.10. An alias resolves to its
// anchored value. Other nodes are rendered as YAML.
func scalarText(node ast.Node, aliases map[*ast.AliasNode]ast.Node) string {
	switch n := node.(type) {
	case *ast.AnchorNode:
		return scalarText(n.Value, aliases)
	case *ast.TagNode:
		return scalarText(n.Value, aliases)
	case *ast.AliasNode:
		if value, ok := aliases[n]; ok {
			return scalarText(value, aliases)
		}
	case *ast.StringNode:
		return n.Value
	case *ast.LiteralNode:
		return strings.TrimRight(n.Value.Value, "\n")
	case *ast.IntegerNode, *ast.FloatNode, *ast.BoolNode:
		return n.GetToken().Value
	}
	return strings.TrimSpace(node.String())
}

// aliasValues maps each alias of the document to the value node it points at.
func aliasValues(doc *ast.DocumentNode) map[*ast.AliasNode]ast.Node {
	resolver := aliasResolver{
		anchors: map[string]ast.Node{},
		aliases: map[*ast.AliasNode]ast.Node{},
	}
	ast.Walk(resolver, doc.Body)
	return resolver.aliases
}

// aliasResolver walks a document in order, as an anchor can be redefined and an
// alias refers to the last definition before it.
type aliasResolver struct {
	anchors map[string]ast.Node
	aliases map[*ast.AliasNode]ast.Node
}

func (r aliasResolver) Visit(node ast.Node) ast.Visitor {
	switch n := node.(type) {
	case *ast.AnchorNode:
		// Registered after its value is walked, so an alias can't resolve to itself.
		ast.Walk(r, n.Value)
		r.anchors[n.Name.GetToken().Value] = n.Value
		return nil
	case *ast.AliasNode:
		if value, ok := r.anchors[n.Value.GetToken().Value]; ok {
			r.aliases[n] = value
		}
		return nil
	}
	return r
}

// alreadySet reports whether every matched node already holds valueToWrite. The
// decoded value is compared so that folded and literal scalars (">-", "|") are not
// flagged as changed by their formatting markers. See issue #8295.
func alreadySet(matched []ast.Node, valueToWrite string) bool {
	for _, node := range matched {
		var decoded string
		if err := goyaml.NodeToValue(node, &decoded); err != nil || decoded != valueToWrite {
			return false
		}
	}

	return len(matched) > 0
}
