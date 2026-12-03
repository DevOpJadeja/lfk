package app

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/janosmiko/lfk/internal/model"
	"github.com/janosmiko/lfk/internal/ui"
)

// unionPickerModel is ctxKeepViewModel (test-ctx Pods list, cursor on api-1)
// plus two more contexts, alpha and zeta, with the picker bound to "|".
func unionPickerModel(t *testing.T) Model {
	t.Helper()
	prev := ui.ActiveKeybindings.ContextPicker
	ui.ActiveKeybindings.ContextPicker = "|"
	t.Cleanup(func() { ui.ActiveKeybindings.ContextPicker = prev })

	m := ctxKeepViewModel(t)
	for _, name := range []string{"alpha", "zeta"} {
		m.client.AddTestContextWithNamespace(name, "https://"+name+".example.local:6443", "default")
		m.discoveredResources[name] = ctxSwitchEntries()
		m.discoveryRefreshedContexts[name] = true
	}
	return m
}

// pickerCursorTo moves the picker cursor onto name.
func pickerCursorTo(t *testing.T, m Model, name string) Model {
	t.Helper()
	for i, it := range m.filteredOverlayItems() {
		if it.Name == name {
			m.overlayCursor = i
			return m
		}
	}
	t.Fatalf("context %q not in picker", name)
	return m
}

func markInPicker(t *testing.T, m Model, names ...string) Model {
	t.Helper()
	for _, name := range names {
		m = pickerCursorTo(t, m, name)
		m, _ = pressOverlay(t, m, " ")
	}
	return m
}

func TestContextPickerUnion_SpaceTogglesMark(t *testing.T) {
	m := openPicker(t, unionPickerModel(t))
	m = markInPicker(t, m, "alpha")
	assert.True(t, m.contextPickerMarked["alpha"])
	assert.Equal(t, overlayContextPicker, m.overlay, "marking keeps the picker open")

	m = markInPicker(t, m, "alpha")
	assert.False(t, m.contextPickerMarked["alpha"], "second space unmarks")
}

func TestContextPickerUnion_MarksSurviveFilter(t *testing.T) {
	m := openPicker(t, unionPickerModel(t))
	m = markInPicker(t, m, "alpha")
	m, _ = pressOverlay(t, m, "/", "z", "e", "enter")
	require.Equal(t, []string{"zeta"}, overlayNames(m))
	m = markInPicker(t, m, "zeta")

	assert.True(t, m.contextPickerMarked["alpha"], "a mark hidden by the filter is kept")
	assert.True(t, m.contextPickerMarked["zeta"])
}

func TestContextPickerUnion_EnterWithMarksOpensUnionKeepingView(t *testing.T) {
	m := openPicker(t, unionPickerModel(t))
	m = markInPicker(t, m, "zeta", "alpha")
	m, cmd := pressOverlay(t, m, "enter")

	assert.Equal(t, overlayNone, m.overlay)
	assert.NotNil(t, cmd)
	assert.True(t, m.unionMode)
	assert.Empty(t, m.unionSetName, "picker unions are ad-hoc")
	assert.True(t, m.unionStartedFromPicker, "back leaves the union for the cluster list")
	assert.Equal(t, []string{"alpha", "zeta"}, m.unionContexts, "members follow the picker order")
	assert.Equal(t, UnionContextSentinel, m.nav.Context)
	assert.Equal(t, model.LevelResources, m.nav.Level, "stays on the resource list")
	assert.Equal(t, podsRef, m.nav.ResourceType.ResourceRef())
	assert.Empty(t, m.contextPickerMarked, "marks are consumed")
}

func TestContextPickerUnion_CarriesAllNamespacesScope(t *testing.T) {
	m := unionPickerModel(t)
	m.allNamespaces = true
	m.selectedNamespaces = nil
	m = openPicker(t, m)
	m = markInPicker(t, m, "alpha", "zeta")
	m, _ = pressOverlay(t, m, "enter")

	require.True(t, m.unionMode)
	assert.True(t, m.allNamespaces)
	assert.Empty(t, m.effectiveNamespace(), "all namespaces fetches every namespace")
}

func TestContextPickerUnion_CarriesMultiNamespaceScope(t *testing.T) {
	m := unionPickerModel(t)
	m.allNamespaces = false
	m.selectedNamespaces = map[string]bool{"team-a": true, "team-b": true}
	m = openPicker(t, m)
	m = markInPicker(t, m, "alpha", "zeta")
	m, _ = pressOverlay(t, m, "enter")

	require.True(t, m.unionMode)
	assert.Equal(t, map[string]bool{"team-a": true, "team-b": true}, m.selectedNamespaces)
	assert.Empty(t, m.ctxSwitchNsAwaitingCheck, "a namespace missing in one member is not pruned")
}

func TestContextPickerUnion_SingleMarkSwitchesContext(t *testing.T) {
	m := openPicker(t, unionPickerModel(t))
	m = markInPicker(t, m, "zeta")
	m = pickerCursorTo(t, m, "alpha")
	m, _ = pressOverlay(t, m, "enter")

	assert.False(t, m.unionMode)
	assert.Equal(t, "zeta", m.nav.Context, "the marked context wins over the cursor row")
}

func TestContextPickerUnion_RefusesMarkPastLimit(t *testing.T) {
	m := unionPickerModel(t)
	for i := range MaxUnionContexts {
		m.client.AddTestContext(fmt.Sprintf("c%d", i), "https://c.example.local:6443")
	}
	m = openPicker(t, m)
	for i := range MaxUnionContexts {
		m = markInPicker(t, m, fmt.Sprintf("c%d", i))
	}
	m = markInPicker(t, m, "zeta")

	assert.Len(t, m.contextPickerMarked, MaxUnionContexts)
	assert.False(t, m.contextPickerMarked["zeta"])
	assert.True(t, m.statusMessageErr)
	assert.Contains(t, m.statusMessage, fmt.Sprintf("at most %d", MaxUnionContexts))
}

func TestContextPickerUnion_ReopenInUnionPremarksMembers(t *testing.T) {
	m := openPicker(t, unionPickerModel(t))
	m = markInPicker(t, m, "alpha", "zeta")
	m, _ = pressOverlay(t, m, "enter")
	require.True(t, m.unionMode)

	m = openPicker(t, m)
	require.Equal(t, overlayContextPicker, m.overlay, "a picker-started union can be changed from the picker")
	assert.Equal(t, map[string]bool{"alpha": true, "zeta": true}, m.contextPickerMarked)
}

func TestContextPickerUnion_UnmarkingToOneLeavesUnion(t *testing.T) {
	m := openPicker(t, unionPickerModel(t))
	m = markInPicker(t, m, "alpha", "zeta")
	m, _ = pressOverlay(t, m, "enter")
	require.True(t, m.unionMode)

	m = openPicker(t, m)
	m = markInPicker(t, m, "zeta")
	m, _ = pressOverlay(t, m, "enter")

	assert.False(t, m.unionMode)
	assert.Nil(t, m.unionContexts)
	assert.Equal(t, "alpha", m.nav.Context)
	assert.Equal(t, model.LevelResources, m.nav.Level)
}

func TestContextPickerUnion_RendersCheckboxesAndHints(t *testing.T) {
	m := openPicker(t, unionPickerModel(t))
	m = markInPicker(t, m, "alpha", "zeta")
	content, _, _, ok := m.renderOverlayContent()
	require.True(t, ok)
	view := stripANSI(content)
	assert.Contains(t, view, "2 marked")
	assert.Contains(t, view, "☑ alpha")

	hints := stripANSI(m.overlayHintBar())
	assert.Contains(t, hints, "mark")
}

func TestContextSwitchReplay_LandsInUnionAfterDiscovery(t *testing.T) {
	m := unionPickerModel(t)
	delete(m.discoveredResources, "alpha")
	m = openPicker(t, m)
	m = markInPicker(t, m, "alpha", "zeta")
	m, _ = pressOverlay(t, m, "enter")
	require.True(t, m.unionMode)
	require.NotNil(t, m.ctxSwitchAwaitingDiscovery, "pods wait for alpha's discovery")

	m.discoveredResources["alpha"] = ctxSwitchEntries()
	m.setMiddleItems(model.BuildSidebarItems(m.discoveredResources["alpha"]))
	got, _, ok := m.replayContextSwitchAfterDiscovery("alpha")

	require.True(t, ok)
	assert.Equal(t, model.LevelResources, got.nav.Level)
	assert.Equal(t, podsRef, got.nav.ResourceType.ResourceRef())
}

func TestContextPickerUnion_FromClusterListStartsInAllNamespaces(t *testing.T) {
	m := unionPickerModel(t)
	m = m.unwindToClusters()
	require.Equal(t, model.LevelClusters, m.nav.Level)
	m.namespace = ""
	m.allNamespaces = false
	m.selectedNamespaces = nil
	m = openPicker(t, m)
	m = markInPicker(t, m, "alpha", "zeta")
	m, _ = pressOverlay(t, m, "enter")

	require.True(t, m.unionMode)
	assert.Equal(t, model.LevelResourceTypes, m.nav.Level)
	assert.True(t, m.allNamespaces)
}

func TestContextPickerUnion_SameMembersIsNoOp(t *testing.T) {
	m := openPicker(t, unionPickerModel(t))
	m = markInPicker(t, m, "alpha", "zeta")
	m, _ = pressOverlay(t, m, "enter")
	before := m.nav

	m = openPicker(t, m)
	m, cmd := pressOverlay(t, m, "enter")
	assert.Nil(t, cmd)
	assert.Equal(t, overlayNone, m.overlay)
	assert.Equal(t, before, m.nav)
}

func TestContextPickerUnion_LandsOnTheRowFromTheSourceCluster(t *testing.T) {
	m := openPicker(t, unionPickerModel(t))
	m = markInPicker(t, m, "alpha", "test-ctx")
	m, _ = pressOverlay(t, m, "enter")
	require.True(t, m.unionMode)

	rows := []model.Item{
		{Name: "api-1", Namespace: "default", Kind: "Pod", ClusterName: "alpha"},
		{Name: "api-1", Namespace: "default", Kind: "Pod", ClusterName: "test-ctx"},
	}
	mdl, _ := m.updateResourcesLoaded(resourcesLoadedMsg{gen: m.requestGen, context: UnionContextSentinel, items: rows})
	got := mdl.(Model)

	sel := got.selectedMiddleItem()
	require.NotNil(t, sel)
	assert.Equal(t, "test-ctx", sel.ClusterName, "the cursor stays on the row the user was on, not a same-named row elsewhere")
}

func TestUnionConfirm_NamesClusterAndNamespace(t *testing.T) {
	m := unionPickerModel(t)
	m.unionMode = true
	m.nav.Context = UnionContextSentinel
	m.actionCtx = actionContext{kind: "Pod", name: "api-1", namespace: "default", context: "alpha"}
	m.confirmAction = "api-1"
	m.overlay = overlayConfirm

	content, _, _, ok := m.renderOverlayConfirm()
	require.True(t, ok)
	view := stripANSI(content)
	assert.Contains(t, view, "Delete api-1?")
	assert.Contains(t, view, "alpha")
	assert.Contains(t, view, "default")
}
