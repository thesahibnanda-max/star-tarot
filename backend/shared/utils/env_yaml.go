package utils

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/samber/lo"
	"go.yaml.in/yaml/v3"
)

var envPlaceholderPattern = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

func ReadParametrisedYAML[T any](input string) (obj T, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			var zero T
			obj = zero
			err = fmt.Errorf("panic in ReadParametrisedYAML: %v", recovered)
		}
	}()

	root, err := expandParametrisedYAML(input)
	if err != nil || root.Kind == 0 {
		return obj, err
	}

	err = root.Decode(&obj)
	return obj, err
}

func ReadParametrisedYAMLStrict[T any](input string) (obj T, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			var zero T
			obj = zero
			err = fmt.Errorf("panic in ReadParametrisedYAMLStrict: %v", recovered)
		}
	}()

	root, err := expandParametrisedYAML(input)
	if err != nil || root.Kind == 0 {
		return obj, err
	}

	expanded, err := yaml.Marshal(&root)
	if err != nil {
		return obj, err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(expanded))
	decoder.KnownFields(true)
	err = decoder.Decode(&obj)
	return obj, err
}

func expandParametrisedYAML(input string) (yaml.Node, error) {
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(input), &root); err != nil {
		return yaml.Node{}, err
	}

	missing := expandEnvInNode(&root)
	if len(missing) > 0 {
		names := lo.Uniq(missing)
		sort.Strings(names)
		return yaml.Node{}, fmt.Errorf("missing environment variables: %s", strings.Join(names, ", "))
	}
	return root, nil
}

func expandEnvInNode(node *yaml.Node) []string {
	var missing []string

	if node.Kind == yaml.ScalarNode && envPlaceholderPattern.MatchString(node.Value) {
		node.Value = envPlaceholderPattern.ReplaceAllStringFunc(node.Value, func(placeholder string) string {
			name := envPlaceholderPattern.FindStringSubmatch(placeholder)[1]
			value, ok := os.LookupEnv(name)
			if !ok {
				missing = append(missing, name)
				return placeholder
			}
			return value
		})
		if node.Style == 0 {
			node.Tag = ""
		}
	}

	for _, child := range node.Content {
		missing = append(missing, expandEnvInNode(child)...)
	}

	return missing
}
