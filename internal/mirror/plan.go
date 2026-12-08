package mirror

import (
	"fmt"
	"sort"
)

// Kind says how one path stands between the two sides.
type Kind string

// The ways a path can stand.
const (
	Unchanged    Kind = "unchanged"
	NewLocal     Kind = "new-local"
	LocalEdit    Kind = "local-edit"
	NewPulled    Kind = "new-pulled"
	PulledChange Kind = "pulled-change"
	RemovedHere  Kind = "removed-here"
	RemovedThere Kind = "removed-there"
	Conflict     Kind = "conflict"
)

// Item is one path and how it stands.
type Item struct {
	Path   string
	Kind   Kind
	Detail string
}

// PlainHasher decrypts a path's encrypted file and returns the hash of its plaintext.
// The planner uses it only for a path with no recorded state that exists on both sides.
type PlainHasher func(rel string) (string, error)

// Plan classifies every path. It reads nothing and writes nothing.
func Plan(plain, enc map[string]string, st State, hasher PlainHasher) []Item {
	paths := map[string]bool{}

	for _, m := range []map[string]string{plain, enc} {
		for p := range m {
			paths[p] = true
		}
	}

	items := make([]Item, 0, len(paths))

	for p := range paths {
		items = append(items, classify(p, plain, enc, st, hasher))
	}

	sort.Slice(items, func(i, j int) bool { return items[i].Path < items[j].Path })

	return items
}

func classify(p string, plain, enc map[string]string, st State, hasher PlainHasher) Item {
	ph, hasP := plain[p]
	eh, hasE := enc[p]
	prev, known := st[p]

	if !known {
		return classifyFresh(p, ph, hasP, hasE, hasher)
	}

	plainChanged := !hasP || ph != prev.Plain
	encChanged := !hasE || eh != prev.Enc

	switch {
	case !plainChanged && !encChanged:
		return Item{Path: p, Kind: Unchanged}
	case !hasP && !encChanged:
		return Item{Path: p, Kind: RemovedHere}
	case !hasE && !plainChanged:
		return Item{Path: p, Kind: RemovedThere}
	case plainChanged && !encChanged:
		return Item{Path: p, Kind: LocalEdit}
	case encChanged && !plainChanged:
		return Item{Path: p, Kind: PulledChange}
	default:
		return Item{Path: p, Kind: Conflict, Detail: "changed on both sides since the last sync"}
	}
}

func classifyFresh(p, ph string, hasP, hasE bool, hasher PlainHasher) Item {
	switch {
	case hasP && !hasE:
		return Item{Path: p, Kind: NewLocal}
	case !hasP && hasE:
		return Item{Path: p, Kind: NewPulled}
	}

	if hasher == nil {
		return Item{Path: p, Kind: Conflict, Detail: "exists on both sides with no record, and no key to compare them"}
	}

	got, err := hasher(p)
	if err != nil {
		return Item{Path: p, Kind: Conflict, Detail: fmt.Sprintf("exists on both sides with no record, and could not be compared: %v", err)}
	}

	if got == ph {
		return Item{Path: p, Kind: Unchanged, Detail: "both sides already match"}
	}

	return Item{Path: p, Kind: Conflict, Detail: "exists on both sides with different contents and no record"}
}
