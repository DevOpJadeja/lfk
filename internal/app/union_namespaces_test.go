package app

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/janosmiko/lfk/internal/model"
	"github.com/janosmiko/lfk/internal/ui"
)

func unionNsModel() Model {
	m := baseModelWithFakeClient()
	m.unionMode = true
	m.unionStartedFromPicker = true
	m.unionContexts = []string{"blue", "green"}
	m.nav.Context = UnionContextSentinel
	m.nav.Level = model.LevelResources
	m.cachedNamespaces = map[string]namespaceCacheEntry{}
	return m
}

func cacheNs(m *Model, kctx string, names ...string) {
	items := make([]model.Item, len(names))
	for i, n := range names {
		items[i] = model.Item{Name: n}
	}
	m.cachedNamespaces[kctx] = namespaceCacheEntry{items: items, names: names, fetchedAt: time.Now()}
}

func overlayItemNames(items []model.Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Name
	}
	return out
}

func TestUnionNamespaceOverlay_MergesMemberNamespaces(t *testing.T) {
	m := unionNsModel()
	cacheNs(&m, "blue", "default", "team-a")
	cacheNs(&m, "green", "default", "team-b")

	mdl, _ := m.handleKeyNamespaceSelector()
	got := mdl.(Model)

	require.Equal(t, overlayNamespace, got.overlay)
	assert.Equal(t, []string{"All Namespaces", "default", "team-a", "team-b"}, overlayItemNames(got.overlayItems))
}

func TestUnionNamespaceOverlay_FetchesMissingMembers(t *testing.T) {
	m := unionNsModel()
	cacheNs(&m, "blue", "default", "team-a")

	mdl, cmd := m.handleKeyNamespaceSelector()
	got := mdl.(Model)

	assert.NotNil(t, cmd, "green's namespaces are fetched")
	assert.Equal(t, []string{"All Namespaces", "default", "team-a"}, overlayItemNames(got.overlayItems))

	mdl, _ = got.updateNamespacesLoaded(namespacesLoadedMsg{
		context: "green", silent: true,
		items: []model.Item{{Name: "default"}, {Name: "team-b"}},
	})
	got = mdl.(Model)
	assert.Equal(t, []string{"All Namespaces", "default", "team-a", "team-b"}, overlayItemNames(got.overlayItems),
		"a member's reply extends the open overlay")
}

func TestUnionNamespaceOverlay_MemberReplyKeepsCursorRow(t *testing.T) {
	m := unionNsModel()
	cacheNs(&m, "blue", "default", "team-a")
	mdl, _ := m.handleKeyNamespaceSelector()
	got := mdl.(Model)
	got.overlayCursor = 2 // team-a

	mdl, _ = got.updateNamespacesLoaded(namespacesLoadedMsg{
		context: "green", silent: true,
		items: []model.Item{{Name: "alpha-ns"}},
	})
	got = mdl.(Model)
	require.Equal(t, "team-a", got.overlayItems[got.overlayCursor].Name)
}

func TestUnionNamespaceOverlay_MemberErrorKeepsOverlayOpen(t *testing.T) {
	m := unionNsModel()
	cacheNs(&m, "blue", "default")
	mdl, _ := m.handleKeyNamespaceSelector()
	got := mdl.(Model)

	mdl, _ = got.updateNamespacesLoaded(namespacesLoadedMsg{
		context: "green", silent: true, err: errors.New("forbidden"),
	})
	got = mdl.(Model)

	assert.Equal(t, overlayNamespace, got.overlay, "one member failing must not close the overlay")
	assert.Equal(t, []string{"All Namespaces", "default"}, overlayItemNames(got.overlayItems))
	assert.Contains(t, got.statusMessage, "green")
}

func TestUnionCanI_AllNamespacesFallsBackToDefault(t *testing.T) {
	m := unionNsModel()
	m.allNamespaces = true
	m.namespace = ""
	assert.Equal(t, "default", m.canINamespace())

	m.allNamespaces = false
	m.namespace = "team-a"
	assert.Equal(t, "team-a", m.canINamespace())
}

func TestUnionNamespaceOverlay_RefreshReloadsEveryMember(t *testing.T) {
	m := unionNsModel()
	cacheNs(&m, "blue", "default")
	cacheNs(&m, "green", "default")
	mdl, _ := m.handleKeyNamespaceSelector()
	got := mdl.(Model)

	mdl, cmd := got.handleNamespaceOverlayKey(keyMsg(ui.ActiveKeybindings.Refresh))
	got = mdl.(Model)
	assert.NotNil(t, cmd)
	assert.Equal(t, overlayNamespace, got.overlay)
	assert.Contains(t, got.statusMessage, "Refreshing namespaces")
}
