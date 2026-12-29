package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestVerifyPart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "part")
	data := []byte("small fixture")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	part := part{"part", int64(len(data)), fmt.Sprintf("%x", sum)}
	if err := verifyPart(context.Background(), path, part); err != nil {
		t.Fatal(err)
	}
	bad := part
	bad.hash = "00"
	if verifyPart(context.Background(), path, bad) == nil {
		t.Fatal("accepted bad hash")
	}
	bad = part
	bad.size++
	if verifyPart(context.Background(), path, bad) == nil {
		t.Fatal("accepted bad size")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if verifyPart(ctx, path, part) == nil {
		t.Fatal("ignored cancellation")
	}
	if verifyPart(context.Background(), path+"-missing", part) == nil {
		t.Fatal("accepted missing file")
	}
}
