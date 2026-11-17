package e2e

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"unicode/utf8"
)

// SelectionRequest identifies an event comparison or an explicit manual scope.
type SelectionRequest struct{ Mode, Base, Head, App string }

// SelectApps chooses from an already validated inventory. uncertain is a reason
// that complete change evidence could not be established.
func SelectApps(current []string, request SelectionRequest, paths []string, uncertain string) (Selection, []string, error) {
	apps := append([]string{}, current...)
	sort.Strings(apps)
	known := map[string]bool{}
	for _, a := range apps {
		if !appOK(a) || known[a] {
			return Selection{}, nil, fmt.Errorf("invalid current app inventory")
		}
		known[a] = true
	}
	switch request.Mode {
	case "manual-app":
		if request.Base != "" || request.Head != "" || !known[request.App] {
			return Selection{}, nil, fmt.Errorf("manual app must name an existing app without revisions")
		}
		a := request.App
		return Selection{Kind: SelectionManualApp, Reason: "explicit app request", RequestedApp: &a}, []string{a}, nil
	case "manual-all":
		if request.Base != "" || request.Head != "" || request.App != "" || len(apps) == 0 {
			return Selection{}, nil, fmt.Errorf("manual all requires a nonempty inventory and no other scope")
		}
		return Selection{Kind: SelectionManualAll, Reason: "explicit all request"}, apps, nil
	case "pr", "push":
		if request.App != "" {
			return Selection{}, nil, fmt.Errorf("event comparison cannot request an app")
		}
	default:
		return Selection{}, nil, fmt.Errorf("unknown selection mode %q", request.Mode)
	}
	selection := Selection{Kind: SelectionAffected, Reason: "complete comparison of app-owned changes"}
	if request.Base != "" {
		b := request.Base
		selection.BaseRevision = &b
	}
	if request.Head != "" {
		h := request.Head
		selection.HeadRevision = &h
	}
	fallback := func(reason string) (Selection, []string, error) {
		selection.Kind = SelectionFallbackAll
		selection.Reason = reason
		if len(apps) == 0 {
			return Selection{}, nil, fmt.Errorf("cannot select all from empty inventory")
		}
		return selection, apps, nil
	}
	if uncertain != "" {
		return fallback(uncertain)
	}
	selected := map[string]bool{}
	for _, p := range paths {
		if !utf8.ValidString(p) || p == "" || strings.ContainsAny(p, "\\\x00") || strings.HasPrefix(p, "/") || path.Clean(p) != p || p == "." || strings.HasPrefix(p, "../") {
			return fallback("malformed changed path evidence")
		}
		parts := strings.Split(p, "/")
		owner := ""
		if len(parts) >= 3 && parts[0] == "catalogue" {
			owner = parts[1]
		}
		if len(parts) >= 4 && parts[0] == "e2e" && parts[1] == "catalogue" {
			owner = parts[2]
		}
		if owner != "" {
			if !appOK(owner) {
				return fallback("malformed app-owned path")
			}
			if known[owner] {
				selected[owner] = true
			}
			continue
		}
		if p == "README.md" || p == "CHANGELOG.md" || p == "LICENSE" || (strings.HasPrefix(p, "docs/") && (strings.HasSuffix(strings.ToLower(p), ".md") || strings.HasSuffix(strings.ToLower(p), ".txt") || strings.HasSuffix(strings.ToLower(p), ".rst"))) || (strings.HasPrefix(p, "_bmad-output/") && strings.HasSuffix(p, ".md")) {
			continue
		}
		if len(apps) == 0 {
			return Selection{}, nil, fmt.Errorf("shared change with empty inventory")
		}
		selection.Kind = SelectionAll
		selection.Reason = "shared or unclassified input changed: " + p
		return selection, apps, nil
	}
	result := make([]string, 0, len(selected))
	for a := range selected {
		result = append(result, a)
	}
	sort.Strings(result)
	if len(result) == 0 {
		selection.Kind = SelectionEmpty
		selection.Reason = "complete comparison has no surviving affected apps"
	}
	return selection, result, nil
}
