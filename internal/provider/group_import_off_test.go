package provider

import (
	"encoding/json"
	"slices"
	"testing"
)

// An off provider is still a valid import target, but the preview must
// distinguish it from a provider that can serve the member now (#8895).
func TestPlanImportOffProvider(t *testing.T) {
	shareHome(t,
		Provider{ID: "a", Name: "A", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"x"}, Off: true},
		Provider{ID: "b", Name: "B", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"x"}},
		Provider{ID: "c", Name: "C", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"x"}, Off: true},
	)
	s := SharedGroup{Magpie: ShareMark, Version: ShareVersion, Group: Group{Name: "Shared", Routing: Ordered, Members: []string{"a/x:high"}}}
	before := len(Groups())
	for _, tc := range []struct {
		name string
		use  map[string]string
		here string
		off  bool
	}{
		{"unchanged", nil, "a/x:high", true},
		{"on provider", map[string]string{"a/x:high": "b/x:high"}, "b/x:high", false},
		{"off provider picked", map[string]string{"a/x:high": "c/x:high"}, "c/x:high", true},
		{"left out", map[string]string{"a/x:high": ""}, "", false},
		{"missing pick", map[string]string{"a/x:high": "gone/x"}, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := PlanImport(s, tc.use, false)
			// Read the public wire shape, so this regression also runs on
			// the old implementation, where the off field was absent.
			raw, err := json.Marshal(plan)
			if err != nil {
				t.Fatal(err)
			}
			var wire struct {
				Members []struct {
					Here string   `json:"here"`
					Off  bool     `json:"off"`
					Same []string `json:"same"`
				} `json:"members"`
			}
			if err := json.Unmarshal(raw, &wire); err != nil || len(wire.Members) != 1 {
				t.Fatalf("preview: %s, %v", raw, err)
			}
			m := wire.Members[0]
			if m.Here != tc.here || m.Off != tc.off {
				t.Errorf("preview member %+v, want here %q, off %v", m, tc.here, tc.off)
			}
			if !slices.Equal(m.Same, []string{"b/x:high"}) {
				t.Errorf("alternatives %v, want only the on provider", m.Same)
			}
		})
	}
	if len(Groups()) != before {
		t.Fatal("preview saved a group")
	}
	res, err := ImportShared(s, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if g := sharedAt(t, res.ID); !slices.Equal(g.Members, s.Group.Members) {
		t.Fatalf("import silently replaced the off provider: %v", g.Members)
	}
	res, err = ImportShared(s, map[string]string{"a/x:high": "b/x:high"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if g := sharedAt(t, res.ID); !slices.Equal(g.Members, []string{"b/x:high"}) {
		t.Fatalf("import ignored the selected online provider: %v", g.Members)
	}
	if err := SetOff("b", true); err != nil {
		t.Fatal(err)
	}
	plan := PlanImport(s, nil, false)
	if plan.Empty || len(plan.Members[0].Same) != 0 {
		t.Fatalf("off member without alternatives can't be kept: %+v", plan)
	}
	if err := SetOff("a", false); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(PlanImport(s, nil, false))
	var wire struct {
		Members []struct{ Off bool } `json:"members"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil || wire.Members[0].Off {
		t.Fatalf("provider switched on still shown off: %s, %v", raw, err)
	}
}
