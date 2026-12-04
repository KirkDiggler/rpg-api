package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

const (
	identityPeople = "people"
	identityProps  = "props"

	shippedKeep = "../../content/reference-keep.yaml"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)
	return raw
}

func decode(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var doc map[string]any
	require.NoError(t, yaml.Unmarshal(raw, &doc))
	return doc
}

// at walks a decoded document down a path of mapping keys.
func at(t *testing.T, doc map[string]any, path ...string) any {
	t.Helper()
	var cur any = doc
	for _, key := range path {
		m, ok := cur.(map[string]any)
		require.True(t, ok, "path %v: %q is not under a mapping", path, key)
		cur, ok = m[key]
		require.True(t, ok, "path %v: %q is missing", path, key)
	}
	return cur
}

func itemIDs(t *testing.T, doc map[string]any) []string {
	t.Helper()
	items, ok := at(t, doc, "room", "scene", "items").([]any)
	require.True(t, ok)
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.(map[string]any)["id"].(string))
	}
	return ids
}

func itemByID(t *testing.T, doc map[string]any, id string) map[string]any {
	t.Helper()
	for _, it := range at(t, doc, "room", "scene", "items").([]any) {
		if m := it.(map[string]any); m["id"] == id {
			return m
		}
	}
	require.Failf(t, "item missing", "no item %q", id)
	return nil
}

func TestJoin_PropsFileFurnitureReplacesThePeopleFiles(t *testing.T) {
	out, warnings, err := Join(readFixture(t, "people-small.yaml"), readFixture(t, "props-small.yaml"), identityPeople)
	require.NoError(t, err)
	require.Empty(t, warnings)

	doc := decode(t, out)
	require.Equal(t, []string{"table", "bell", "chair", "shelf"}, itemIDs(t, doc))
	require.Equal(t, map[string]any{"x": 4, "y": 0, "z": 3}, itemByID(t, doc, "bell")["transform"])

	decls := at(t, doc, "room", "room", "propDeclarations").(map[string]any)
	require.Len(t, decls, 4)
	require.Equal(t, false, decls["bell"].(map[string]any)["blocksMovement"])

	require.Len(t, at(t, doc, "room", "room", "walls"), 2)
	require.Len(t, at(t, doc, "room", "scene", "groups"), 1)
	require.Equal(t, map[string]any{"props-arrangement": map[string]any{"kind": "ring"}},
		at(t, doc, "room", "room", "arrangementDeclarations"))
	require.Equal(t, "group-props", at(t, doc, "room", "scene", "groups").([]any)[0].(map[string]any)["id"])

	require.Equal(t, []any{map[string]any{"id": "region-props", "cells": []any{map[string]any{"r": 0, "q": []any{[]any{0, 5}}}}}},
		at(t, doc, "room", "room", "regions"))

	// The people file's own parts stay.
	monsters := at(t, doc, "room", "room", "monsterDeclarations").([]any)
	require.Len(t, monsters, 2)
	require.Equal(t, "guard-1", monsters[0].(map[string]any)["id"])
	require.Contains(t, at(t, doc, "room", "room", "propBindings"), "bell")
	require.Len(t, at(t, doc, "room", "scene", "mapLabels"), 1)
	require.Len(t, at(t, doc, "room", "room", "partyStart"), 1)
}

func TestJoin_APropOnlyThePeopleFileHasIsKept(t *testing.T) {
	props := strings.Replace(string(readFixture(t, "props-small.yaml")), "id: bell", "id: bellrope", 1)
	props = strings.Replace(props, "      bell:\n        blocksMovement: false\n", "      bellrope:\n        blocksMovement: false\n", 1)

	out, warnings, err := Join(readFixture(t, "people-small.yaml"), []byte(props), identityPeople)
	require.NoError(t, err)
	require.Empty(t, warnings)

	doc := decode(t, out)
	require.Equal(t, []string{"table", "bellrope", "chair", "shelf", "bell"}, itemIDs(t, doc))

	decls := at(t, doc, "room", "room", "propDeclarations").(map[string]any)
	require.Len(t, decls, 5)
	require.Contains(t, decls, "bell")
	// Order: the props file's four, then the one only the people file has.
	idx := func(key string) int { return bytes.Index(out, []byte("\n      "+key+":\n")) }
	require.Less(t, idx("shelf"), idx("bell"))
	require.Equal(t, true, decls["bell"].(map[string]any)["blocksMovement"])
}

func TestJoin_IdentityFollowsTheFlag(t *testing.T) {
	cases := []struct {
		identity string
		key      string
		suffix   string
	}{
		{identityPeople, "people-site", "people"},
		{identityProps, "props-site", "props"},
	}
	for _, tc := range cases {
		t.Run(tc.identity, func(t *testing.T) {
			out, _, err := Join(readFixture(t, "people-small.yaml"), readFixture(t, "props-small.yaml"), tc.identity)
			require.NoError(t, err)
			doc := decode(t, out)
			require.Equal(t, tc.key, at(t, doc, "key"))
			require.Equal(t, tc.suffix+"-room", at(t, doc, "room", "id"))
			require.Equal(t, strings.ToUpper(tc.suffix[:1])+tc.suffix[1:]+" Room", at(t, doc, "room", "name"))
			require.Equal(t, tc.suffix+"-scene", at(t, doc, "room", "scene", "id"))
			require.Equal(t, strings.ToUpper(tc.suffix[:1])+tc.suffix[1:]+" Scene", at(t, doc, "room", "scene", "name"))
		})
	}
}

func TestJoin_WarnsOfABindingWithNoProp(t *testing.T) {
	// The positive first: a join with no such problem warns of nothing.
	_, warnings, err := Join(readFixture(t, "people-small.yaml"), readFixture(t, "props-small.yaml"), identityPeople)
	require.NoError(t, err)
	require.Empty(t, warnings)

	// The people file's bell binding with no bell anywhere.
	people := readFixture(t, "people-small.yaml")
	props := strings.Replace(string(readFixture(t, "props-small.yaml")), "id: bell", "id: bellrope", 1)
	props = strings.Replace(props, "      bell:\n        blocksMovement: false\n", "      bellrope:\n        blocksMovement: false\n", 1)
	// Drop the people file's bell item and declaration so the binding is orphaned.
	orphaned := strings.Replace(string(people), "      - id: bell\n        kind: prop\n        assetRef: test:props:bell\n        label: Bell\n        transform:\n          x: 1\n          y: 0\n          z: 1\n", "", 1)
	orphaned = strings.Replace(orphaned, "items:\n    groups", "items: []\n    groups", 1)
	orphaned = strings.Replace(orphaned, "    propDeclarations:\n      bell:\n        blocksMovement: true\n        footprint:\n          width: 0.5\n          depth: 0.5\n", "    propDeclarations: {}\n", 1)
	require.NotEqual(t, string(people), orphaned)

	_, warnings, err = Join([]byte(orphaned), []byte(props), identityPeople)
	require.NoError(t, err)
	require.Equal(t, []string{`prop binding "bell" has no placed prop`}, warnings)
}

func TestJoin_WarnsOfACreatureOutsideEveryRegion(t *testing.T) {
	_, warnings, err := Join(readFixture(t, "people-small.yaml"), readFixture(t, "props-small.yaml"), identityPeople)
	require.NoError(t, err)
	require.Empty(t, warnings)

	people := strings.Replace(string(readFixture(t, "people-small.yaml")), "            q: 2\n", "            q: 9\n", 1)
	_, warnings, err = Join([]byte(people), readFixture(t, "props-small.yaml"), identityPeople)
	require.NoError(t, err)
	require.Equal(t, []string{`creature "guard-2" starts at q 9 r 0, which is in no region`}, warnings)
}

func TestJoin_RefusesBadInput(t *testing.T) {
	people := readFixture(t, "people-small.yaml")
	props := readFixture(t, "props-small.yaml")
	cases := []struct {
		name     string
		people   []byte
		props    []byte
		identity string
	}{
		{"people is a list", []byte("- a\n- b\n"), props, identityPeople},
		{"props is a list", people, []byte("- a\n- b\n"), identityPeople},
		{"people is empty", []byte(""), props, identityPeople},
		{"people lacks room", []byte("key: x\n"), props, identityPeople},
		{"props lacks room", people, []byte("key: x\n"), identityPeople},
		{"people lacks room.scene", []byte("room:\n  room: {}\n"), props, identityPeople},
		{"props lacks room.scene", people, []byte("room:\n  room: {}\n"), identityPeople},
		{"people lacks room.room", []byte("room:\n  scene: {}\n"), props, identityPeople},
		{"props lacks room.room", people, []byte("room:\n  scene: {}\n"), identityPeople},
		{"identity is neither", people, props, "both"},
		{"identity is empty", people, props, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, _, err := Join(tc.people, tc.props, tc.identity)
			require.Error(t, err)
			require.Nil(t, out)
		})
	}
}

func TestJoin_TheShippedKeepJoinedWithItselfIsTheSameSite(t *testing.T) {
	raw, err := os.ReadFile(shippedKeep)
	require.NoError(t, err)

	out, warnings, err := Join(raw, raw, identityPeople)
	require.NoError(t, err)
	require.Empty(t, warnings)
	require.Equal(t, decode(t, raw), decode(t, out))

	_, err = sessionworld.Compile(out)
	require.NoError(t, err)
}

func TestJoin_KeepsThePeopleFilesComments(t *testing.T) {
	out, _, err := Join(readFixture(t, "people-small.yaml"), readFixture(t, "props-small.yaml"), identityPeople)
	require.NoError(t, err)
	require.Contains(t, string(out), "# the first creature stands by the bell\n      - id: guard-1")
}

func TestJoin_RegionEdgesAreInclusive(t *testing.T) {
	// The props fixture's one region is row r 0, q [[0, 5]].
	cases := []struct {
		name string
		q    int
		warn bool
	}{
		{"on lo", 0, false},
		{"on hi", 5, false},
		{"below lo", -1, true},
		{"above hi", 6, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			people := strings.Replace(string(readFixture(t, "people-small.yaml")), "            q: 2\n", fmt.Sprintf("            q: %d\n", tc.q), 1)
			_, warnings, err := Join([]byte(people), readFixture(t, "props-small.yaml"), identityPeople)
			require.NoError(t, err)
			if tc.warn {
				require.Equal(t, []string{fmt.Sprintf(`creature "guard-2" starts at q %d r 0, which is in no region`, tc.q)}, warnings)
			} else {
				require.Empty(t, warnings)
			}
		})
	}
}

func TestJoin_ANullListOrMapIsAnEmptyOne(t *testing.T) {
	people := string(readFixture(t, "people-small.yaml"))
	props := string(readFixture(t, "props-small.yaml"))

	t.Run("props items null keeps the people items", func(t *testing.T) {
		nulled := strings.Replace(props, "    items:\n      - id: table", "    items:\n    xitems:\n      - id: table", 1)
		out, _, err := Join([]byte(people), []byte(nulled), identityPeople)
		require.NoError(t, err)
		require.Equal(t, []string{"bell"}, itemIDs(t, decode(t, out)))
	})
	t.Run("people items null takes the props items", func(t *testing.T) {
		nulled := strings.Replace(people, "    items:\n      - id: bell", "    items:\n    xitems:\n      - id: bell", 1)
		out, _, err := Join([]byte(nulled), []byte(props), identityPeople)
		require.NoError(t, err)
		require.Equal(t, []string{"table", "bell", "chair", "shelf"}, itemIDs(t, decode(t, out)))
	})
	t.Run("props propDeclarations null keeps the people declarations", func(t *testing.T) {
		nulled := strings.Replace(props, "    propDeclarations:\n      table:", "    propDeclarations:\n    xdecls:\n      table:", 1)
		out, _, err := Join([]byte(people), []byte(nulled), identityPeople)
		require.NoError(t, err)
		require.Equal(t, []string{"bell"}, keysOf(t, at(t, decode(t, out), "room", "room", "propDeclarations")))
	})
	t.Run("people propDeclarations null takes the props declarations", func(t *testing.T) {
		nulled := strings.Replace(people, "    propDeclarations:\n      bell:", "    propDeclarations:\n    xdecls:\n      bell:", 1)
		out, _, err := Join([]byte(nulled), []byte(props), identityPeople)
		require.NoError(t, err)
		require.Len(t, at(t, decode(t, out), "room", "room", "propDeclarations"), 4)
	})
}

func keysOf(t *testing.T, v any) []string {
	t.Helper()
	m, ok := v.(map[string]any)
	require.True(t, ok)
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func TestJoin_AnItemWithNoIDIsNeverDropped(t *testing.T) {
	noID := "      - kind: prop\n        label: Nameless\n"
	people := strings.Replace(string(readFixture(t, "people-small.yaml")), "    groups: []\n", noID+"    groups: []\n", 1)
	props := strings.Replace(string(readFixture(t, "props-small.yaml")), "    groups:\n", strings.Replace(noID, "Nameless", "Anonymous", 1)+"    groups:\n", 1)

	out, _, err := Join([]byte(people), []byte(props), identityPeople)
	require.NoError(t, err)
	items := at(t, decode(t, out), "room", "scene", "items").([]any)
	labels := make([]any, 0, len(items))
	for _, it := range items {
		labels = append(labels, it.(map[string]any)["label"])
	}
	// The props file's five in order, then the people file's id-less one.
	require.Equal(t, []any{"Table", "Bell", "Chair", "Shelf", "Anonymous", "Nameless"}, labels)
}
