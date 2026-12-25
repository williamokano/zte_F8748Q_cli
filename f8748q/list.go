package f8748q

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// listItem is an entry of a list in which the router gives each entry an ID.
type listItem[T any] interface {
	comparable
	itemID() string
	// content returns the entry without its ID, in a form in which entries that
	// mean the same are equal.
	content() T
}

// confirmList waits until the router has exactly the wanted entries. It ignores
// IDs, because the router might number the entries again.
func confirmList[T listItem[T]](ctx context.Context, c *Client, id string, load func(context.Context) ([]T, error), before, want []T) ([]T, error) {
	var got []T
	err := c.confirm(ctx, id, func() (done bool, err error) {
		got, err = load(ctx)
		return sameContents(got, want), err
	})
	if errors.Is(err, errNotApplied) && !sameContents(got, before) {
		return nil, errors.New("the entries are not as expected after the change: list them to see what happened")
	}
	return got, err
}

func sameContents[T listItem[T]](a, b []T) bool {
	return maps.Equal(countContents(a), countContents(b))
}

func countContents[T listItem[T]](items []T) map[T]int {
	counts := map[T]int{}
	for _, item := range items {
		counts[item.content()]++
	}
	return counts
}

// findContent returns the entry with the same content, whatever its ID. If
// there are several, it prefers one whose ID is preferred.
func findContent[T listItem[T]](items []T, like T, preferred func(id string) bool) T {
	var found T
	for _, item := range items {
		if item.content() == like.content() && (found.itemID() == "" || preferred(item.itemID())) {
			found = item
		}
	}
	return found
}

// findAdded returns the entry that was added. It prefers a new ID, in case there
// already was an identical entry.
func findAdded[T listItem[T]](before, after []T, added T) T {
	return findContent(after, added, func(id string) bool {
		return !slices.ContainsFunc(before, func(item T) bool { return item.itemID() == id })
	})
}

var itemNumberPattern = regexp.MustCompile(`^[1-9][0-9]*$`)

// parseItemID returns the canonical form of an ID that is a prefix and a number.
func parseItemID(id, prefix, kind string) (string, error) {
	if len(id) > len(prefix) && strings.EqualFold(id[:len(prefix)], prefix) && itemNumberPattern.MatchString(id[len(prefix):]) {
		return prefix + id[len(prefix):], nil
	}
	return "", fmt.Errorf("invalid %s ID: expected %s1, %s2, ...", kind, prefix, prefix)
}

// printable reports whether text has only valid characters that show up as text.
func printable(text string) bool {
	return utf8.ValidString(text) && !strings.ContainsFunc(text, func(r rune) bool { return !unicode.IsPrint(r) })
}
