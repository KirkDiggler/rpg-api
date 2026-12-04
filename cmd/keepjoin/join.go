package main

import (
	"bytes"
	"errors"
	"fmt"

	"gopkg.in/yaml.v3"
)

// Document keys the join reads or writes.
const (
	keyKey                     = "key"
	keyID                      = "id"
	keyName                    = "name"
	keyRoom                    = "room"
	keyScene                   = "scene"
	keyItems                   = "items"
	keyGroups                  = "groups"
	keyWalls                   = "walls"
	keyRegions                 = "regions"
	keyPropDeclarations        = "propDeclarations"
	keyPropBindings            = "propBindings"
	keyArrangementDeclarations = "arrangementDeclarations"
	keyMonsterDeclarations     = "monsterDeclarations"

	// IdentityPeople and IdentityProps name which file's identity the
	// joined site carries.
	IdentityPeople = "people"
	IdentityProps  = "props"

	yamlIndent = 2
)

// Errors a join refuses with.
var (
	ErrNotAMapping     = errors.New("not a YAML mapping")
	ErrMissingSection  = errors.New("missing section")
	ErrBadIdentity     = errors.New("identity must be people or props")
	ErrNotAListOrMap   = errors.New("section has the wrong shape")
	errMissingNodeKind = errors.New("document is empty")
)

// site is one parsed input: the document root and the three mappings the
// join works in.
type site struct {
	doc   *yaml.Node
	root  *yaml.Node // top-level mapping
	room  *yaml.Node // room
	scene *yaml.Node // room.scene
	rm    *yaml.Node // room.room
}

func parseSite(label string, raw []byte) (*site, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil, fmt.Errorf("%s: %w", label, errMissingNodeKind)
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s: top level: %w", label, ErrNotAMapping)
	}
	s := &site{doc: &doc, root: root}
	var err error
	if s.room, err = section(label, root, keyRoom); err != nil {
		return nil, err
	}
	if s.scene, err = section(label, s.room, keyScene); err != nil {
		return nil, err
	}
	if s.rm, err = section(label, s.room, keyRoom); err != nil {
		return nil, err
	}
	return s, nil
}

func section(label string, parent *yaml.Node, key string) (*yaml.Node, error) {
	v := mapValue(parent, key)
	if v == nil {
		return nil, fmt.Errorf("%s: %q: %w", label, key, ErrMissingSection)
	}
	if v.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s: %q: %w", label, key, ErrNotAMapping)
	}
	return v, nil
}

// mapValue returns the value node under key in a mapping, or nil.
func mapValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// mapSet replaces the value under key, keeping the existing key node (and its
// comments); a missing key is appended at the end of the mapping.
func mapSet(m *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = value
			return
		}
	}
	m.Content = append(m.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		value)
}

// withShape returns a fresh node of the given kind that takes the style and
// comments of the people file's node, in block style when it has content and
// flow style when empty.
func withShape(kind yaml.Kind, like *yaml.Node, content []*yaml.Node) *yaml.Node {
	n := &yaml.Node{Kind: kind, Content: content}
	if kind == yaml.SequenceNode {
		n.Tag = "!!seq"
	} else {
		n.Tag = "!!map"
	}
	if len(content) == 0 {
		n.Style = yaml.FlowStyle
	}
	if like != nil {
		n.HeadComment, n.LineComment, n.FootComment = like.HeadComment, like.LineComment, like.FootComment
	}
	return n
}

// isNull reports whether a node is an absent value written as `key:` or `~`.
func isNull(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Tag == "!!null"
}

func entryID(n *yaml.Node) string {
	if n.Kind != yaml.MappingNode {
		return ""
	}
	if v := mapValue(n, keyID); v != nil {
		return v.Value
	}
	return ""
}

// mergeList: every props entry in order, then every people entry whose id is
// not among them.
func mergeList(parent, props *yaml.Node, key string) error {
	pv := mapValue(props, key)
	if pv == nil {
		return nil
	}
	if isNull(pv) {
		pv = withShape(yaml.SequenceNode, nil, nil)
	}
	if pv.Kind != yaml.SequenceNode {
		return fmt.Errorf("%q: %w", key, ErrNotAListOrMap)
	}
	mine := mapValue(parent, key)
	if mine == nil {
		mapSet(parent, key, pv)
		return nil
	}
	if isNull(mine) {
		mine = withShape(yaml.SequenceNode, mine, nil)
	}
	if mine.Kind != yaml.SequenceNode {
		return fmt.Errorf("%q: %w", key, ErrNotAListOrMap)
	}
	// An entry with no id is never matched, so never dropped.
	seen := make(map[string]bool, len(pv.Content))
	content := append([]*yaml.Node{}, pv.Content...)
	for _, e := range pv.Content {
		if id := entryID(e); id != "" {
			seen[id] = true
		}
	}
	for _, e := range mine.Content {
		if id := entryID(e); id == "" || !seen[id] {
			content = append(content, e)
		}
	}
	mapSet(parent, key, withShape(yaml.SequenceNode, mine, content))
	return nil
}

// mergeMap: every props entry in order, then every people entry whose key is
// not among them.
func mergeMap(parent, props *yaml.Node, key string) error {
	pv := mapValue(props, key)
	if pv == nil {
		return nil
	}
	if isNull(pv) {
		pv = withShape(yaml.MappingNode, nil, nil)
	}
	if pv.Kind != yaml.MappingNode {
		return fmt.Errorf("%q: %w", key, ErrNotAListOrMap)
	}
	mine := mapValue(parent, key)
	if mine == nil {
		mapSet(parent, key, pv)
		return nil
	}
	if isNull(mine) {
		mine = withShape(yaml.MappingNode, mine, nil)
	}
	if mine.Kind != yaml.MappingNode {
		return fmt.Errorf("%q: %w", key, ErrNotAListOrMap)
	}
	seen := make(map[string]bool, len(pv.Content)/2)
	content := append([]*yaml.Node{}, pv.Content...)
	for i := 0; i+1 < len(pv.Content); i += 2 {
		seen[pv.Content[i].Value] = true
	}
	for i := 0; i+1 < len(mine.Content); i += 2 {
		if !seen[mine.Content[i].Value] {
			content = append(content, mine.Content[i], mine.Content[i+1])
		}
	}
	mapSet(parent, key, withShape(yaml.MappingNode, mine, content))
	return nil
}

// takeProps replaces the people file's value with the props file's, when the
// props file has one.
func takeProps(parent, props *yaml.Node, key string) {
	if pv := mapValue(props, key); pv != nil {
		mapSet(parent, key, pv)
	}
}

// Join writes the people document with the props file's furniture and layout
// and the named file's identity. See the keep-cast S2 slice for the table of
// what is taken from which file.
func Join(people, props []byte, identity string) (out []byte, warnings []string, err error) {
	if identity != IdentityPeople && identity != IdentityProps {
		return nil, nil, fmt.Errorf("%q: %w", identity, ErrBadIdentity)
	}
	pe, err := parseSite("people", people)
	if err != nil {
		return nil, nil, err
	}
	pr, err := parseSite("props", props)
	if err != nil {
		return nil, nil, err
	}

	if err = mergeList(pe.scene, pr.scene, keyItems); err != nil {
		return nil, nil, fmt.Errorf("room.scene: %w", err)
	}
	takeProps(pe.scene, pr.scene, keyGroups)
	takeProps(pe.rm, pr.rm, keyWalls)
	takeProps(pe.rm, pr.rm, keyRegions)
	takeProps(pe.rm, pr.rm, keyArrangementDeclarations)
	if err = mergeMap(pe.rm, pr.rm, keyPropDeclarations); err != nil {
		return nil, nil, fmt.Errorf("room.room: %w", err)
	}

	if identity == IdentityProps {
		for _, p := range []struct {
			from, to *yaml.Node
			key      string
		}{
			{pr.root, pe.root, keyKey},
			{pr.room, pe.room, keyID},
			{pr.room, pe.room, keyName},
			{pr.scene, pe.scene, keyID},
			{pr.scene, pe.scene, keyName},
		} {
			takeProps(p.to, p.from, p.key)
		}
	}

	warnings, err = warn(pe)
	if err != nil {
		return nil, nil, err
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(yamlIndent)
	if err := enc.Encode(pe.doc); err != nil {
		return nil, nil, fmt.Errorf("encode: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, nil, fmt.Errorf("encode: %w", err)
	}
	return buf.Bytes(), warnings, nil
}

type regionDoc struct {
	Cells []struct {
		R int      `yaml:"r"`
		Q [][2]int `yaml:"q"`
	} `yaml:"cells"`
}

type monsterDoc struct {
	ID           string `yaml:"id"`
	StartingCell *struct {
		Location *struct {
			Q int `yaml:"q"`
			R int `yaml:"r"`
		} `yaml:"location"`
	} `yaml:"startingCell"`
}

// warn reports what the joined site leaves dangling: a binding with no placed
// prop, and a creature whose start cell is in no region.
func warn(s *site) ([]string, error) {
	var warnings []string

	placed := map[string]bool{}
	if items := mapValue(s.scene, keyItems); items != nil && items.Kind == yaml.SequenceNode {
		for _, it := range items.Content {
			placed[entryID(it)] = true
		}
	}
	if b := mapValue(s.rm, keyPropBindings); b != nil && b.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(b.Content); i += 2 {
			if id := b.Content[i].Value; !placed[id] {
				warnings = append(warnings, fmt.Sprintf("prop binding %q has no placed prop", id))
			}
		}
	}

	var regions []regionDoc
	if r := mapValue(s.rm, keyRegions); r != nil {
		if err := r.Decode(&regions); err != nil {
			return nil, fmt.Errorf("room.room.regions: %w", err)
		}
	}
	rows := map[int][][2]int{}
	for _, reg := range regions {
		for _, c := range reg.Cells {
			rows[c.R] = append(rows[c.R], c.Q...)
		}
	}
	var monsters []monsterDoc
	if m := mapValue(s.rm, keyMonsterDeclarations); m != nil {
		if err := m.Decode(&monsters); err != nil {
			return nil, fmt.Errorf("room.room.monsterDeclarations: %w", err)
		}
	}
	for _, m := range monsters {
		if m.StartingCell == nil || m.StartingCell.Location == nil {
			continue
		}
		q, r := m.StartingCell.Location.Q, m.StartingCell.Location.R
		inside := false
		for _, span := range rows[r] {
			if q >= span[0] && q <= span[1] {
				inside = true
				break
			}
		}
		if !inside {
			warnings = append(warnings, fmt.Sprintf("creature %q starts at q %d r %d, which is in no region", m.ID, q, r))
		}
	}
	return warnings, nil
}
