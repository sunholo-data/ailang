package pipeline

import (
	"bytes"
	"encoding/gob"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/core"
	"github.com/sunholo-data/ailang/internal/types"
)

// Supply malformed tables through the encoder so the real store stamps the
// exact bytes under test. A digest mismatch must not mask a decoder bug.
func TestCacheArtifacts_DuplicateKeys(t *testing.T) {
	const moduleID, key = "test/duplicates", "duplicate-key"
	keys := []string{"x", "y", "x"}
	refs := []int32{1, 1, 2}
	intNode := coreTINode{Tag: ctiTagCon, Name: "int"}
	boolNode := coreTINode{Tag: ctiTagCon, Name: "bool"}

	check := func(t *testing.T, blob any, filename string) {
		t.Helper()
		var buf bytes.Buffer
		if err := gob.NewEncoder(&buf).Encode(blob); err != nil {
			t.Fatal(err)
		}
		cs := newArtifactTestStore(t)
		if filename == artifactCoreName {
			cs.artifactCodec.encodeCore = func(*core.Program) ([]byte, error) { return buf.Bytes(), nil }
		} else {
			cs.artifactCodec.encodeCoreTI = func(types.CoreTypeInfo) ([]byte, error) { return buf.Bytes(), nil }
		}
		mustStoreArtifacts(t, cs, moduleID, key, testCachedModule(moduleID, 42))
		got, err := cs.LoadArtifacts(moduleID, key)
		var failure *cacheArtifactError
		if got != nil || !errors.As(err, &failure) || failure.Reason != artifactInvalidReason ||
			failure.Stage != "decoding" || filepath.Base(failure.Path) != filename || !strings.Contains(failure.Err.Error(), "duplicate") {
			t.Fatalf("want duplicate key decoding failure for %s, loaded=%t err=%v", filename, got != nil, err)
		}
	}

	t.Run("node IDs", func(t *testing.T) {
		check(t, coreTIBlob{Format: coreTIDAGFormat, Nodes: []coreTINode{intNode, boolNode}, IDs: []uint64{7, 8, 7}, Roots: refs}, artifactCoreTIName)
	})
	for name, tag := range map[string]uint8{"record type": ctiTagRecord, "open record type": ctiTagRecordOpen, "row": ctiTagRow} {
		t.Run(name, func(t *testing.T) {
			check(t, coreTIBlob{Format: coreTIDAGFormat, Nodes: []coreTINode{intNode, boolNode, {Tag: tag, Keys: keys, Kids: refs}}, IDs: []uint64{7}, Roots: []int32{3}}, artifactCoreTIName)
		})
	}
	for name, tag := range map[string]uint8{"record": ceTagRecord, "update": ceTagRecordUpdate} {
		t.Run(name, func(t *testing.T) {
			check(t, coreFlatBlob{Format: coreFlatFormat, Decls: []int32{3}, Exprs: []coreFlatExpr{
				{Tag: ceTagVar, Name: "a"}, {Tag: ceTagVar, Name: "b"}, {Tag: tag, A: 1, Keys: keys, Kids: refs},
			}}, artifactCoreName)
		})
	}
	t.Run("pattern", func(t *testing.T) {
		check(t, coreFlatBlob{Format: coreFlatFormat, Decls: []int32{2}, Exprs: []coreFlatExpr{
			{Tag: ceTagVar, Name: "a"}, {Tag: ceTagMatch, A: 1, Arms: []coreFlatArm{{Pattern: 3, Body: 1}}},
		}, Patterns: []coreFlatPattern{{Tag: cpTagVar, Name: "a"}, {Tag: cpTagWildcard}, {Tag: cpTagRecord, Keys: keys, Kids: refs}}}, artifactCoreName)
	})
}

func TestCacheArtifacts_SharedReferences(t *testing.T) {
	// Repeated references are valid when the keys are distinct.
	const moduleID, key = "test/shared", "shared-key"
	cs := newArtifactTestStore(t)
	cm := testCachedModule(moduleID, 42)
	v := cm.Core.Decls[0]
	cm.Core.Decls[0] = &core.Record{Fields: map[string]core.CoreExpr{"x": v, "y": v}}
	typ := &types.TCon{Name: "int"}
	cm.CoreTI = types.CoreTypeInfo{7: typ, 8: typ}
	mustStoreArtifacts(t, cs, moduleID, key, cm)
	got, err := cs.LoadArtifacts(moduleID, key)
	if err != nil {
		t.Fatal(err)
	}
	fields := got.Core.Decls[0].(*core.Record).Fields
	if fields["x"] == nil || fields["y"] == nil || got.CoreTI[7] == nil || got.CoreTI[8] == nil {
		t.Fatal("lost distinct keys with shared references")
	}
}
