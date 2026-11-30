package main

import (
	"fmt"
	"slices"
	"testing"
)

func TestBoundedMapLatest(t *testing.T) {
	tests := []struct {
		name       string
		limit      int
		added      int
		wantTotal  int
		wantLatest []string
	}{
		{name: "empty store", limit: 5, added: 0, wantTotal: 0, wantLatest: []string{}},
		{name: "fewer than 3", limit: 5, added: 2, wantTotal: 2, wantLatest: []string{"u2@x", "u1@x"}},
		{name: "exactly 3", limit: 5, added: 3, wantTotal: 3, wantLatest: []string{"u3@x", "u2@x", "u1@x"}},
		{name: "wrap-around after the limit", limit: 4, added: 9, wantTotal: 4, wantLatest: []string{"u9@x", "u8@x", "u7@x"}},
		{name: "limit smaller than 3", limit: 2, added: 5, wantTotal: 2, wantLatest: []string{"u5@x", "u4@x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newBoundedMap[string, user](tt.limit)
			for i := 1; i <= tt.added; i++ {
				email := fmt.Sprintf("u%d@x", i)
				m.Add(email, user{ID: int64(i), Email: email})
			}
			total, latest := m.Latest(3)
			if total != tt.wantTotal || !slices.Equal(latest, tt.wantLatest) {
				t.Errorf("got total=%d latest=%v, want total=%d latest=%v", total, latest, tt.wantTotal, tt.wantLatest)
			}
		})
	}
}
