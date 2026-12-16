package shelf

import (
	"bytes"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestProgressStream(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want []int
	}{
		{"\r 0%\r\x1b[33m12.3%\x1b[0m\r12%\r97,4 %\r100%\n", []int{0, 12, 97, 100}},
		{"███ 512 KiB / 1 MiB\r███ 1.5 MB / 2 MB\n", []int{50, 75}},
		{"mise █░ 1/100 · tools\rBuilding [4/10]\r(8/10) Installing\n", []int{1, 40, 80}},
		{"Installing 1 of 4 files\r3 of 5\r  8/10\r1.5/2 MB\r2 MiB of 4 MiB\n", []int{25, 60, 80, 75, 50}},
		{"12/16/2026\r2026-12-16 12:34:00\rfoo v1.2.3/3.4.5\n", nil},
		{"2026/3/7\n../1/2\nhttps://host/a%20b\n120%\n-10%\n1/0\n9/5\n", nil},
		{strings.Repeat("x", 4000) + " 52％", []int{52}},
	} {
		for _, step := range []int{1, 3, 8192} {
			var dst bytes.Buffer
			var got []int
			w := trackProgress(&dst, func(value int) { got = append(got, value) })
			for i := 0; i < len(tc.in); i += step {
				part := tc.in[i:min(len(tc.in), i+step)]
				n, e := io.WriteString(w, part)
				if n != len(part) || e != nil {
					t.Fatal(n, e)
				}
			}
			if !slices.Equal(got, tc.want) || dst.String() != tc.in {
				t.Errorf("step=%d: got %v, want %v", step, got, tc.want)
			}
		}
	}
	if trackProgress(io.Discard, nil) != io.Discard {
		t.Fatal("tracking enabled without a receiver")
	}
}
