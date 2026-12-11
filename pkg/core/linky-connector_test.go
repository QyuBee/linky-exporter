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

func TestParseFrame(t *testing.T) {
	good := []string{"ADCO 031864097577 P", "BASE 012345678 /", "PAPP 00450 *"}
	values, err := parseFrame(append([]string{""}, good...))
	if err != nil || len(values) != 3 || values[0][1] != "031864097577" {
		t.Fatalf("parseFrame(good) = %v, %v ; want 3 groups, nil", values, err)
	}

	// One damaged group (here the meter id) rejects the frame: no series without linky_id, no index at 0.
	damaged := []string{"ADCO 03186409757 P", "BASE 012345678 /", "PAPP 00450 *"}
	if values, err := parseFrame(damaged); err == nil {
		t.Fatalf("parseFrame(damaged) = %v, nil ; want an error", values)
	}

	// Frame started in its middle (stray STX): valid groups, but no meter id first.
	if values, err := parseFrame([]string{"BASE 012345678 /", "PAPP 00450 *"}); err == nil {
		t.Fatalf("parseFrame(no meter id) = %v, nil ; want an error", values)
	}

	if values, err := parseFrame([]string{"\r", ""}); err == nil {
		t.Fatalf("parseFrame(empty) = %v, nil ; want an error", values)
	}
}
