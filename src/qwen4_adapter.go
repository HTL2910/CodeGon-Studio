package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"

	"strings"
)

type part struct {
	name string
	size int64
	hash string
}

var qwen4Parts = []part{
	{"Qwen4-35B-A3B-UD-Q3_K_XL-00001-of-00002.gguf", 19360743520, "8f74f0d5a9dda914c5dc2046249002d529cdbb84155559514921779d68b61810"},
	{"Qwen4-35B-A3B-UD-Q3_K_XL-00002-of-00002.gguf", 11520258240, "419b93856e79a6f2338160d98d3b6b75042c57786af92c3010405b7b808dc4b4"},
}

func verifyPart(ctx context.Context, path string, expected part) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || st.Size() != expected.size {
		return fmt.Errorf("Sai kích thước tệp: %s", expected.name)
	}
	h := sha256.New()
	buf := make([]byte, 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := f.Read(buf)
		if n > 0 {
			_, _ = h.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), expected.hash) {
		return fmt.Errorf("Sai mã SHA-256: %s", expected.name)
	}
	return nil
}
