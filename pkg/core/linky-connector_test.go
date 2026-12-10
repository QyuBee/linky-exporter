package core

import (
	"reflect"
	"testing"
)

func TestParseGroup(t *testing.T) {
	var tests = []struct {
		line string
		want []string
		ok   bool
	}{
		{"ADCO 031864097577 P", []string{"ADCO", "031864097577"}, true},
		{"BASE 012345678 /\r", []string{"BASE", "012345678"}, true},
		{"PAPP 00450 *", []string{"PAPP", "00450"}, true},
		{"ADSC\t031864097577\tF", []string{"ADSC", "031864097577"}, true},
		{"", nil, false},
		{"\r", nil, false},
		{"BASE", nil, false},
		{"BASE 012345679 /", nil, false},
		{"BASE 01234\x0078 /", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			got, ok := parseGroup(tt.line)
			if ok != tt.ok || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseGroup(%q) = %v, %v ; want %v, %v", tt.line, got, ok, tt.want, tt.ok)
			}
		})
	}
}
