package app

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/janosmiko/lfk/internal/model"
)

// Multi-select in the context picker: Space marks contexts, Enter with two or
// more marked opens an ad-hoc union view of them that keeps the current
// resource type, row and namespace scope.

// unionMemberMarks pre-marks the members of the union view in progress.
func (m Model) unionMemberMarks() map[string]bool {
	if !m.unionMode || len(m.unionContexts) == 0 {
		return nil
	}
	marked := make(map[string]bool, len(m.unionContexts))
	for _, c := range m.unionContexts {
		marked[c] = true
	}
	return marked
}

// toggleContextPickerMark flips the mark on the cursor row and moves down,
// like Space in the namespace selector.
func (m Model) toggleContextPickerMark(items []model.Item) (tea.Model, tea.Cmd) {
	if m.overlayCursor < 0 || m.overlayCursor >= len(items) {
		return m, nil
	}
	name := items[m.overlayCursor].Name
	marked := maps.Clone(m.contextPickerMarked)
	if marked == nil {
		marked = make(map[string]bool)
	}
	if marked[name] {
		delete(marked, name)
	} else {
		if len(marked) >= MaxUnionContexts {
			m.setStatusMessage(fmt.Sprintf("A union view takes at most %d contexts", MaxUnionContexts), true)
			return m, scheduleStatusClear()
		}
		marked[name] = true
	}
	m.contextPickerMarked = marked
	m.overlayCursor = clampOverlayCursor(m.overlayCursor, 1, len(items)-1)
	return m, nil
}

// markedContexts returns the marked contexts in picker (kubeconfig) order.
func (m Model) markedContexts() []string {
	var out []string
	for _, name := range m.contextNames() {
		if m.contextPickerMarked[name] {
			out = append(out, name)
		}
	}
	return out
}

// applyContextPickerSelection acts on Enter: two or more marks open a union
// view, a single mark switches to it, and no marks switch to the cursor row.
func (m Model) applyContextPickerSelection(items []model.Item) (tea.Model, tea.Cmd) {
	marked := m.markedContexts()
	switch {
	case len(marked) > 1:
		return m.openUnionFromPicker(marked)
	case len(marked) == 1:
		return m.selectContextFromPicker(marked[0])
	case m.overlayCursor >= 0 && m.overlayCursor < len(items):
		return m.selectContextFromPicker(items[m.overlayCursor].Name)
	}
	return m, nil
}

// openUnionFromPicker leaves the current view for the cluster list, enters
// the union view of contexts and lands back on the resource type and row the
// user was on. The namespace scope carries over unchanged: a namespace that a
// member lacks simply contributes no rows there.
func (m Model) openUnionFromPicker(contexts []string) (tea.Model, tea.Cmd) {
	m = m.closeContextPicker()
	if m.unionMode && slices.Equal(contexts, m.unionContexts) {
		return m, nil
	}
	opts := StartupOptions{UnionContexts: contexts, Namespaces: []string{"picker"}}
	var contextExists func(string) bool
	if m.client != nil {
		contextExists = m.client.ContextExists
	}
	if err := ValidateUnionOptions(opts, contextExists); err != nil {
		m.setStatusMessage(err.Error(), true)
		return m, scheduleStatusClear()
	}

	kept := m.captureKeptView(contexts[0])
	scope := pickerUnionScope(m.captureNamespaceScope())
	if !m.unionMode {
		m.rememberScope(m.nav.Context)
	}
	m = m.unwindToClusters()
	if m.nav.Level != model.LevelClusters {
		m.setStatusMessage("Could not leave the current view for the union view", true)
		return m, scheduleStatusClear()
	}
	m.ctxSwitchNsAwaitingCheck = ""
	m.ctxSwitchNsPendingItem = ""

	m, enterCmd := m.enterUnionView(unionEntry{contexts: contexts}, scope)
	m.setStatusMessage("Union view: "+strings.Join(contexts, ", "), false)
	mdl, landCmd := m.landOrAwaitKeptView(kept)
	return mdl, tea.Batch(enterCmd, landCmd)
}

// pickerUnionScope falls back to all namespaces when the picker was opened
// with no namespace in scope (e.g. from the cluster list).
func pickerUnionScope(s nsScope) nsScope {
	if !s.allNamespaces && s.namespace == "" && len(s.selectedNamespaces) == 0 {
		s.allNamespaces = true
	}
	return s
}
