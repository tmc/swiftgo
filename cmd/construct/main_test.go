package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSelectPath(t *testing.T) {
	seeds := seedSet("Swift.Int,Swift.String")
	tests := []struct {
		name string
		rows []detail
		want result
	}{
		{
			name: "deterministic candidate",
			rows: []detail{
				accepted("Widget.init", "init", "Widget", []param{{Type: "Swift.Int"}}, nil),
				accepted("Widget.count.getter", "var", "Widget", nil, []string{"Swift.Int"}, "get"),
				accepted("Alpha.init", "init", "Alpha", nil, nil),
				accepted("Alpha.name.getter", "var", "Alpha", nil, []string{"Swift.String"}, "get"),
			},
			want: result{Disposition: "CANDIDATE", Type: "Alpha", Construct: "Alpha.init", Observe: "Alpha.name.getter"},
		},
		{
			name: "unseedable constructor",
			rows: []detail{
				accepted("Widget.init", "init", "Widget", []param{{Type: "Other"}}, nil),
				accepted("Widget.count.getter", "var", "Widget", nil, []string{"Swift.Int"}, "get"),
			},
			want: result{Disposition: "BLOCKED", Missing: "construction edge", Reason: "no public seedable constructor or static factory"},
		},
		{
			name: "method observer with seedable input",
			rows: []detail{
				accepted("Widget.init", "init", "Widget", nil, nil),
				accepted("Widget.value", "func", "Widget", []param{{Type: "Swift.String"}}, []string{"Swift.Int"}),
			},
			want: result{Disposition: "CANDIDATE", Type: "Widget", Construct: "Widget.init", Observe: "Widget.value"},
		},
		{
			name: "frozen direct field is not an observer",
			rows: []detail{
				accepted("SwiftUI.EventModifiers.init", "init", "EventModifiers", []param{{Type: "Swift.Int"}}, nil),
				{Identity: "SwiftUI.EventModifiers.rawValue.getter", Name: "rawValue", Kind: "var", Reason: "frozen receiver", SignatureKnown: true, Public: true, ParentType: "EventModifiers", ParentFrozen: true, Results: []string{"Swift.Int"}},
			},
			want: result{Disposition: "BLOCKED", Type: "EventModifiers", Missing: "observation edge", Reason: "frozen receiver direct-field observation"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := selectPath(tt.rows, seeds); got != tt.want {
				t.Errorf("selectPath() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestJSONLResult(t *testing.T) {
	rows, err := read(strings.NewReader(`{"identity":"Widget.init","kind":"init","signature_known":true,"public":true,"parent_type":"Widget","params":[{"type":"Swift.Int"}]}
{"identity":"Widget.count.getter","kind":"var","signature_known":true,"public":true,"parent_type":"Widget","results":["Swift.Int"],"accessors":["get"]}
`))
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(selectPath(rows, seedSet("Swift.Int")))
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"disposition":"CANDIDATE","type":"Widget","construct":"Widget.init","observe":"Widget.count.getter"}`
	if string(data) != want {
		t.Errorf("JSON = %s, want %s", data, want)
	}
}

func accepted(identity, kind, parent string, params []param, results []string, accessors ...string) detail {
	return detail{
		Identity: identity, Name: identity, Kind: kind,
		SignatureKnown: true, Public: true, ParentType: parent,
		Params: params, Results: results, Accessors: accessors,
	}
}
