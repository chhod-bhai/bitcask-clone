package store

import (
	"path/filepath"
	"testing"
)

type testKeyValues struct {
	key   string
	value string
}

type testCase struct {
	name         string
	storeEntries []testKeyValues
	keyToCheck   string
	want         string
}

func TestStoreRebuild(t *testing.T) {
	// cases
	// 1. repeated entries for a single key , always latest entry is considered
	// 2. if latest entry for a key is a tombstone, it should not be present in the final index
	// 3. if a key entry is not present in the file, no entry in the store
	tests := []testCase{
		{
			"should pick latest entry",
			[]testKeyValues{
				{"a", "a"},
				{"b", "a"},
				{"a", "c"},
			},
			"a",
			"c",
		},
		{
			"key with a tombstone does not appear",
			[]testKeyValues{
				{"a", "a"},
				{"b", "a"},
				{"a", ""},
			},
			"a",
			"",
		},
		{
			"non existing key does not appear",
			[]testKeyValues{
				{"a", "a"},
				{"b", "a"},
				{"a", ""},
			},
			"c",
			"",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "1.temp.data")
			s := Open(path)
			for _, kv := range tt.storeEntries {
				if kv.value == "" {
					s.Delete(kv.key)
				} else {
					s.Put(kv.key, kv.value)
				}
			}
			s.Close()

			s = Open(path)
			s.RebuildIndex()
			got, err := s.Get(tt.keyToCheck)
			if err != nil {
				t.Errorf("error fetching value for key to check %+v\n", err)
			}
			if got != tt.want {
				t.Fatalf("Test(%s) failed: got: (%s), want (%s)", tt.name, got, tt.want)
			}
			s.Close()
		})
	}
}
