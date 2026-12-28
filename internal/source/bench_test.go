package source_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jacoelho/rvw/internal/gittest"
	"github.com/jacoelho/rvw/internal/source"
	"github.com/jacoelho/rvw/internal/source/sourcetest"
)

// BenchmarkResolve resolves the last commit of a repository whose last commit modifies n small
// files, with every blob present or with a few old blobs removed.
func BenchmarkResolve(b *testing.B) {
	for _, n := range []int{1000, 5000} {
		for _, missing := range []bool{false, true} {
			b.Run(fmt.Sprintf("files=%d/missing=%v", n, missing), func(b *testing.B) {
				r := gittest.NewRepo(b)
				for _, side := range []string{"old", "new"} {
					for i := range n {
						r.Write(fmt.Sprintf("d%02d/f%05d.txt", i%50, i), fmt.Sprintf("%s %d\nshared\n", side, i))
					}
					r.Commit(side)
				}
				want := source.RenameDetectionFull
				if missing {
					want = source.RenameDetectionMissingBlobs
					for _, i := range []int{7, n / 2, n - 1} {
						r.RemoveBlob("HEAD~1", fmt.Sprintf("d%02d/f%05d.txt", i%50, i))
					}
				}
				repo := sourcetest.Open(b, r.Dir)
				check := func() {
					snap, err := repo.Resolve(b.Context(), quiet, source.Last())
					if err != nil {
						b.Fatal(err)
					}
					if snap.FileCount() != n || snap.RenameDetection() != want {
						b.Fatalf("%d files, rename detection %v; want %d, %v", snap.FileCount(), snap.RenameDetection(), n, want)
					}
				}
				check()
				b.ReportAllocs()
				for b.Loop() {
					check()
				}
			})
		}
	}
}

// BenchmarkSearch searches the last commit of a repository whose last commit adds 1,000 files of
// 10,000 lines, for a needle on every hundredth line (the result reaches the match limit) and one
// on a single line.
func BenchmarkSearch(b *testing.B) {
	r := gittest.NewRepo(b)
	r.Write("keep.txt", "base\n")
	r.Commit("base")
	const files, lines = 1000, 10_000
	for i := range files {
		var content strings.Builder
		for l := range lines {
			switch {
			case l%100 == 0:
				fmt.Fprintf(&content, "common token %d\n", l)
			case i == files/2 && l == lines/2+1:
				content.WriteString("the rare token\n")
			default:
				fmt.Fprintf(&content, "line %d of file %d\n", l, i)
			}
		}
		r.Write(fmt.Sprintf("d%02d/f%04d.txt", i%50, i), content.String())
	}
	r.Commit("head")
	snap := sourcetest.Resolve(b, sourcetest.Open(b, r.Dir), source.Last())
	for _, tc := range []struct {
		needle string
		want   int
	}{
		{"common token", 500},
		{"rare token", 1},
	} {
		b.Run(strings.ReplaceAll(tc.needle, " ", "-"), func(b *testing.B) {
			n, err := source.NewSearchText(tc.needle)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				res, err := snap.Search(b.Context(), n)
				if err != nil || len(res.Matches) != tc.want {
					b.Fatalf("Search(%q) = %d matches, %v; want %d", tc.needle, len(res.Matches), err, tc.want)
				}
			}
		})
	}
}
