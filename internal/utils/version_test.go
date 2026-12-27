package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCompareGoVersions_Prerelease(t *testing.T) {
	// Real releases from the oldest to the newest
	ordered := []string{
		"go1.9.7", "go1.10beta2", "go1.10rc1", "go1.10", "go1.10.8",
		"go1.20rc3", "go1.20", "go1.20.14",
		"go1.21rc2", "go1.21rc4", "go1.21.0", "go1.21.13",
		"go1.27.5", "go1.28rc1",
	}

	for i, v1 := range ordered {
		for j, v2 := range ordered {
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			assert.Equal(t, want, CompareGoVersions(v1, v2), "CompareGoVersions(%s, %s)", v1, v2)
		}
	}
}

func TestLatestGoVersion(t *testing.T) {
	tests := []struct {
		name     string
		versions []string
		want     string
	}{
		{"empty list", nil, ""},
		{"stable versions", []string{"1.9.7", "1.25.10", "1.25.9"}, "1.25.10"},
		{"stable before a newer pre-release", []string{"1.27.5", "1.28rc1"}, "1.27.5"},
		{"only pre-releases", []string{"1.27rc3", "1.28beta1", "1.28rc2", "1.28rc1"}, "1.28rc2"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, LatestGoVersion(tt.versions))
		})
	}
}
