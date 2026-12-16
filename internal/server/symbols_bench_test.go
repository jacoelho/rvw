package server_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func BenchmarkGoFileReview(b *testing.B) {
	const files, comments = 1000, 500
	base, head := map[string]string{}, map[string]string{}
	old := "package main\nfunc main() {\n" + strings.Repeat("\tprintln(1)\n", 9996) + "\tprintln(2)\n}\n"
	updated := strings.Replace(old, "println(2)", "println(3)", 1)
	for i := range files {
		name := fmt.Sprintf("d%04d/main.go", i)
		base[name], head[name] = old, updated
	}
	seed := make([]seedComment, comments)
	for i := range seed {
		target := targetDTO{Target: "file", Path: fmt.Sprintf("d%04d/main.go", i)}
		seed[i] = seedComment{targetDTO: target, Body: fmt.Sprintf("review %d", i)}
	}
	s := newBenchServer(b, base, head, seedDoc(b, seed...))
	if s.snap.FileCount() != files || !bytes.Contains(s.get("/api/file?i=0"), []byte("println")) {
		b.Fatal("expected changed Go file")
	}
	b.ReportAllocs()
	var n int
	for b.Loop() {
		n = len(s.get("/api/file?i=0"))
	}
	b.ReportMetric(float64(n), "reply-B")
}
