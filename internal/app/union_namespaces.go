package app

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/janosmiko/lfk/internal/model"
)

// The namespace selector of a union view lists the namespaces of every
// member, deduplicated, so a namespace that exists in only one cluster can
// still be picked. Each member's list loads in the background and extends the
// open overlay when it lands.

// unionNamespaceOverlayActive reports whether the namespace selector lists the
// merged namespaces of the union members (not the union-set startup picker).
func (m Model) unionNamespaceOverlayActive() bool {
	return m.isUnionSentinel() && m.pendingUnionSetName == ""
}

// isUnionNamespaceOverlayReply reports whether a namespace list for kctx
// belongs to the open merged namespace selector.
func (m Model) isUnionNamespaceOverlayReply(kctx string) bool {
	return m.overlay == overlayNamespace && m.unionNamespaceOverlayActive() &&
		slices.Contains(m.unionContexts, kctx)
}

// mergedUnionNamespaces returns the cached namespaces of all union members,
// deduplicated by name and sorted.
func (m Model) mergedUnionNamespaces() []model.Item {
	seen := make(map[string]bool)
	var out []model.Item
	for _, kctx := range m.unionContexts {
		for _, it := range m.cachedNamespaces[kctx].items {
			if seen[it.Name] {
				continue
			}
			seen[it.Name] = true
			out = append(out, it)
		}
	}
	slices.SortFunc(out, func(a, b model.Item) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// seedUnionNamespaceOverlay fills the opened namespace selector from the
// cached member lists and refreshes the members that are missing or stale.
func (m Model) seedUnionNamespaceOverlay() (tea.Model, tea.Cmd) {
	m.overlayItems = buildNamespaceOverlayItems(m.mergedUnionNamespaces())
	m.overlayCursor = namespaceOverlayCursor(m.overlayItems, m.namespace, m.allNamespaces)
	m.loading = false
	cmds := make([]tea.Cmd, 0, len(m.unionContexts))
	for _, kctx := range m.unionContexts {
		cmds = append(cmds, m.ensureNamespaceCacheFreshForContext(kctx))
	}
	return m, tea.Batch(cmds...)
}

// reloadUnionNamespaces re-fetches every member's namespace list (the
// selector's refresh key).
func (m Model) reloadUnionNamespaces() tea.Cmd {
	cmds := make([]tea.Cmd, 0, len(m.unionContexts))
	for _, kctx := range m.unionContexts {
		cmds = append(cmds, m.loadNamespacesForContext(kctx, true))
	}
	return tea.Batch(cmds...)
}

// refreshUnionNamespaceOverlay rebuilds the open selector after a member's
// list arrived, keeping the cursor on the row it was on.
func (m *Model) refreshUnionNamespaceOverlay() {
	var current string
	if items := m.filteredOverlayItems(); m.overlayCursor >= 0 && m.overlayCursor < len(items) {
		current = items[m.overlayCursor].Name
	}
	m.overlayItems = buildNamespaceOverlayItems(m.mergedUnionNamespaces())
	for i, it := range m.filteredOverlayItems() {
		if it.Name == current {
			m.overlayCursor = i
			return
		}
	}
}

// unionNamespaceOverlayError reports a member whose namespaces could not be
// listed without closing the selector the other members still fill.
func (m Model) unionNamespaceOverlayError(msg namespacesLoadedMsg) (tea.Model, tea.Cmd) {
	m.setStatusMessage(fmt.Sprintf("Namespaces of %s: %v", msg.context, msg.err), true)
	return m, scheduleStatusClear()
}
