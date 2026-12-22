package models

import (
	"testing"

	"gorm.io/datatypes"
)

func newUpstreamGroup(t *testing.T, upstreams string, remainsEnabled bool) *Group {
	t.Helper()
	return &Group{
		Upstreams:          datatypes.JSON([]byte(upstreams)),
		EnableRemainsQuery: remainsEnabled,
	}
}

func TestHasMiniMaxUpstream(t *testing.T) {
	cases := []struct {
		name      string
		upstreams string
		want      bool
	}{
		{"miniMax upstream", `[{"url":"https://api.minimaxi.com/v1","weight":1}]`, true},
		{"mixed upstreams", `[{"url":"https://api.openai.com","weight":1},{"url":"https://API.MINIMAXI.COM/v1","weight":1}]`, true},
		{"other upstream", `[{"url":"https://api.openai.com","weight":1}]`, false},
		{"path contains host string", `[{"url":"https://example.com/api.minimaxi.com/v1","weight":1}]`, false},
		{"empty upstream list", `[]`, false},
		{"invalid json", `not-json`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := newUpstreamGroup(t, c.upstreams, false).HasMiniMaxUpstream(); got != c.want {
				t.Errorf("HasMiniMaxUpstream() = %v, want %v", got, c.want)
			}
		})
	}
}

func TestShouldQueryRemains(t *testing.T) {
	miniMax := `[{"url":"https://api.minimaxi.com/v1","weight":1}]`
	other := `[{"url":"https://api.openai.com","weight":1}]`

	cases := []struct {
		name      string
		upstreams string
		enabled   bool
		want      bool
	}{
		{"enabled with miniMax upstream", miniMax, true, true},
		{"disabled with miniMax upstream", miniMax, false, false},
		{"enabled with other upstream", other, true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := newUpstreamGroup(t, c.upstreams, c.enabled).ShouldQueryRemains(); got != c.want {
				t.Errorf("ShouldQueryRemains() = %v, want %v", got, c.want)
			}
		})
	}
}
