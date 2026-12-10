package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

type testSettings struct {
	name  string
	count int
}

func withName(name string) Option[testSettings] {
	return func(s *testSettings) { s.name = name }
}

func withCount(count int) Option[testSettings] {
	return func(s *testSettings) { s.count = count }
}

func TestApplyOptions(t *testing.T) {
	defaults := testSettings{name: "default", count: 1}

	tests := []struct {
		name string
		opts []Option[testSettings]
		want testSettings
	}{
		{
			name: "no options keeps defaults",
			want: defaults,
		},
		{
			name: "single option updates one field",
			opts: []Option[testSettings]{withCount(10)},
			want: testSettings{name: "default", count: 10},
		},
		{
			name: "options apply in order",
			opts: []Option[testSettings]{withName("first"), withCount(5), withName("second")},
			want: testSettings{name: "second", count: 5},
		},
		{
			name: "nil option is skipped",
			opts: []Option[testSettings]{withName("set"), nil, withCount(3)},
			want: testSettings{name: "set", count: 3},
		},
		{
			name: "all nil options keep defaults",
			opts: []Option[testSettings]{nil, nil},
			want: defaults,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := defaults
			ApplyOptions(&got, tt.opts...)
			assert.Equal(t, tt.want, got)
		})
	}
}
