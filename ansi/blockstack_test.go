package ansi

import (
	"bytes"
	"testing"
)

func TestBlockStackParentWithoutParent(t *testing.T) {
	for _, tc := range []struct {
		name  string
		stack BlockStack
	}{
		{"empty", nil},
		{"root", BlockStack{{Block: &bytes.Buffer{}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parent := tc.stack.Parent()
			if parent.Block == nil || parent.Block.Len() != 0 {
				t.Fatal("expected an empty parent buffer")
			}
		})
	}
}

func TestBlockStackParentWithParent(t *testing.T) {
	var stack BlockStack
	root := BlockElement{Block: bytes.NewBufferString("root")}
	stack.Push(root)
	stack.Push(BlockElement{Block: bytes.NewBufferString("child")})
	if got := stack.Parent(); got.Block != root.Block {
		t.Fatal("expected the previous block")
	}
}
