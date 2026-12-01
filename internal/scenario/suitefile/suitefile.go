// Package suitefile writes scenario suites that lspdev generates, such as
// converted recordings and fuzz reproducers, as YAML whose keys keep the
// order they were given, so a generated suite reads top to bottom like
// one written by hand.
package suitefile

import (
	"bytes"

	"go.yaml.in/yaml/v3"
)

// Map is a YAML mapping that keeps its keys in order.
type Map []KV

// KV is one key of a Map.
type KV struct {
	V any
	K string
}

// MarshalYAML builds the mapping node.
func (m Map) MarshalYAML() (any, error) {
	n := &yaml.Node{Kind: yaml.MappingNode}
	for _, e := range m {
		var k, v yaml.Node
		k.SetString(e.K)
		if err := v.Encode(e.V); err != nil {
			return nil, err
		}
		n.Content = append(n.Content, &k, &v)
	}
	return n, nil
}

// Flow is a list of strings written on one line.
type Flow []string

// MarshalYAML builds the sequence node in flow style.
func (f Flow) MarshalYAML() (any, error) {
	var n yaml.Node
	if err := n.Encode([]string(f)); err != nil {
		return nil, err
	}
	n.Style = yaml.FlowStyle
	return &n, nil
}

// Encode writes v as YAML indented by two spaces.
func Encode(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
