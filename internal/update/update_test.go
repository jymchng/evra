package update

import "testing"

func TestNewer(t *testing.T) {
	cases := []struct {
		tag, cur string
		want     bool
	}{
		{"v0.8.14", "v0.8.13", true},
		{"v0.8.13", "v0.8.13", false},
		{"v0.9.0", "0.8.99", true},
		{"v0.8.12", "v0.8.13", false},
		{"v0.8.14", "dev", true},
		{"garbage", "v0.1.0", false},
		{"v1.0.0", "v0.8.13-dev", true},
	}
	for _, c := range cases {
		if got := Newer(c.tag, c.cur); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.tag, c.cur, got)
		}
	}
}
