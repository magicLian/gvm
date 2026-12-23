package utils

import (
	"testing"
)

// TestCompareVersions 校验版本比较的各个分支，尤其是字符串序会判错的那几组。
func TestCompareVersions(t *testing.T) {
	cases := []struct {
		name string
		a, b string
		want int // -1 表示 a<b，0 表示相等，1 表示 a>b
	}{
		// 字符串序会判错：'9' > '1'，但 1.9.0 小于 1.10.0。
		{"two-digit minor is larger", "1.10.0", "1.9.0", 1},
		{"shorter version against longer", "1.9", "1.10.0", -1},

		{"patch decides", "1.24.13", "1.24.9", 1},
		{"minor decides", "1.25.1", "1.24.13", 1},
		{"major decides", "2.0.0", "1.99.0", 1},

		{"equal", "1.25.1", "1.25.1", 0},
		{"equal ignoring leading v", "v1.25.1", "1.25.1", 0},

		// 解析不了的一律排在可解析版本之后。
		{"unparsable against parsable", "backup", "1.24.0", -1},
		{"parsable against unparsable", "1.24.0", "backup", 1},
		{"both unparsable falls back to string order", "alpha", "beta", -1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := CompareVersions(tc.a, tc.b)
			if got != tc.want {
				t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

// TestCompareVersionsIsSymmetric 校验比较的对称性，避免排序结果依赖元素顺序。
func TestCompareVersionsIsSymmetric(t *testing.T) {
	versions := []string{"1.9.0", "1.10.0", "1.25.1", "1.24.13", "backup", "1.24.0"}

	for _, a := range versions {
		for _, b := range versions {
			forward := CompareVersions(a, b)
			backward := CompareVersions(b, a)
			if forward != -backward {
				t.Errorf("CompareVersions(%q, %q) = %d but reversed = %d", a, b, forward, backward)
			}
		}
	}
}
