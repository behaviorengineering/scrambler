package mirror

import (
	"errors"
	"testing"
)

const (
	nameBoth      = "both"
	nameGonePlain = "gone-plain"
	nameMatch     = "match"
)

func kinds(items []Item) map[string]Kind {
	m := map[string]Kind{}
	for _, it := range items {
		m[it.Path] = it.Kind
	}

	return m
}

func TestPlanWithState(t *testing.T) {
	plain := map[string]string{"same": "p1", "edited": "p2x", "pulled": "p3", nameBoth: "p4x", "gone-enc": "p6", "new": "n"}
	enc := map[string]string{"same": "e1", "edited": "e2", "pulled": "e3x", nameBoth: "e4x", nameGonePlain: "e5", "pulled-new": "z"}
	st := State{
		"same":        {"p1", "e1"},
		"edited":      {"p2", "e2"},
		"pulled":      {"p3", "e3"},
		nameBoth:      {"p4", "e4"},
		nameGonePlain: {"p5", "e5"},
		"gone-enc":    {"p6", "e6"},
	}

	want := map[string]Kind{
		"same": Unchanged, "edited": LocalEdit, "pulled": PulledChange, nameBoth: Conflict,
		nameGonePlain: RemovedHere, "gone-enc": RemovedThere, "new": NewLocal, "pulled-new": NewPulled,
	}

	got := kinds(Plan(plain, enc, st, nil))
	for p, k := range want {
		if got[p] != k {
			t.Errorf("%s: got %q, want %q", p, got[p], k)
		}
	}
}

func TestPlanDeletedOneSideChangedOtherIsConflict(t *testing.T) {
	st := State{"a": {"p", "e"}, "b": {"p", "e"}}
	got := kinds(Plan(map[string]string{"b": "px"}, map[string]string{"a": "ex"}, st, nil))

	if got["a"] != Conflict || got["b"] != Conflict {
		t.Errorf("got %v, want both conflicts", got)
	}
}

func TestPlanFreshCloneComparesContents(t *testing.T) {
	plain := map[string]string{nameMatch: "h1", "differ": "h2"}
	enc := map[string]string{nameMatch: "e", "differ": "e"}
	hasher := func(rel string) (string, error) {
		if rel == nameMatch {
			return "h1", nil
		}

		return "other", nil
	}

	got := kinds(Plan(plain, enc, State{}, hasher))
	if got[nameMatch] != Unchanged || got["differ"] != Conflict {
		t.Errorf("got %v, want match unchanged and differ in conflict", got)
	}
}

func TestPlanFreshCloneWithoutKeyOrWithFailure(t *testing.T) {
	plain, enc := map[string]string{"a": "h"}, map[string]string{"a": "e"}

	if got := kinds(Plan(plain, enc, State{}, nil)); got["a"] != Conflict {
		t.Errorf("no hasher: got %v, want conflict", got)
	}

	failing := func(string) (string, error) { return "", errors.New("no key") }
	if got := Plan(plain, enc, State{}, failing); got[0].Kind != Conflict || got[0].Detail == "" {
		t.Errorf("failing hasher: got %+v, want a conflict with a reason", got)
	}
}
