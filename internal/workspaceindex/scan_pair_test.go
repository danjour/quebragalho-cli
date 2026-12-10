package workspaceindex

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestScanPairMatchesIndependentScans(t *testing.T) {
	root := t.TempDir()
	files := []string{
		"a/very/deep/path/one.go",
		"a/very/deep/path/two.go",
		"a/very/deep/path/three.go",
		"a/very/deep/path/four.go",
		"a/very/deep/path/five.go",
		"a/very/deep/path/six.go",
		"a/very/deep/path/seven.go",
		"a/very/deep/path/eight.go",
		"a/very/deep/path/nine.go",
		"b/one.go",
		"b/two.go",
		"c/one.go",
		"root.go",
		"z.go",
	}
	for _, name := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("package fixture\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	firstOptions := Options{MaxFiles: 9, MaxDepth: 6}
	secondOptions := Options{MaxFiles: 4, MaxDepth: 3}
	first, second := ScanPair(root, firstOptions, secondOptions)
	wantFirst, wantFirstErr := Scan(root, firstOptions)
	wantSecond, wantSecondErr := Scan(root, secondOptions)
	if first.Err != wantFirstErr || second.Err != wantSecondErr {
		t.Fatalf("errors differ: got %v/%v want %v/%v", first.Err, second.Err, wantFirstErr, wantSecondErr)
	}
	if !reflect.DeepEqual(first.Summary, wantFirst) {
		t.Fatalf("first summary differs\ngot:  %#v\nwant: %#v", first.Summary, wantFirst)
	}
	if !reflect.DeepEqual(second.Summary, wantSecond) {
		t.Fatalf("second summary differs\ngot:  %#v\nwant: %#v", second.Summary, wantSecond)
	}
	if !first.Summary.Truncated || !second.Summary.Truncated {
		t.Fatalf("fixture should exercise truncation: first=%v second=%v", first.Summary.Truncated, second.Summary.Truncated)
	}
}

func TestScanPairMatchesIndependentScansAcrossNestedShapes(t *testing.T) {
	for seed := int64(0); seed < 5; seed++ {
		t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) {
			root := t.TempDir()
			random := rand.New(rand.NewSource(seed))
			for index := 0; index < 120; index++ {
				depth := random.Intn(7)
				parts := []string{}
				for level := 0; level < depth; level++ {
					parts = append(parts, fmt.Sprintf("d%d", random.Intn(5)))
				}
				parts = append(parts, fmt.Sprintf("f%03d.go", index))
				name := filepath.Join(root, filepath.FromSlash(filepath.Join(parts...)))
				if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte("package fixture\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			firstOptions := Options{MaxFiles: 37, MaxDepth: 4}
			secondOptions := Options{MaxFiles: 11, MaxDepth: 2}
			first, second := ScanPair(root, firstOptions, secondOptions)
			wantFirst, wantFirstErr := Scan(root, firstOptions)
			wantSecond, wantSecondErr := Scan(root, secondOptions)
			if first.Err != wantFirstErr || second.Err != wantSecondErr {
				t.Fatalf("errors differ: got %v/%v want %v/%v", first.Err, second.Err, wantFirstErr, wantSecondErr)
			}
			if !reflect.DeepEqual(first.Summary, wantFirst) {
				t.Fatalf("first summary differs\ngot:  %#v\nwant: %#v", first.Summary, wantFirst)
			}
			if !reflect.DeepEqual(second.Summary, wantSecond) {
				t.Fatalf("second summary differs\ngot:  %#v\nwant: %#v", second.Summary, wantSecond)
			}
		})
	}
}
