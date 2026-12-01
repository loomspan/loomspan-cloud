package cloudbackend

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestCatalogStore(t *testing.T) {
	peer, backend := newCatalogTestPeer(t, nil), New()
	peer.publish("sales", jvmOne, "P1", "generation-A")
	connectCatalogPeer(t, peer, backend)
	store := catalogStore{root: t.TempDir()}
	if _, err := readCatalogPeer(t.Context(), backend, store, "sales"); err != nil {
		t.Fatal(err)
	}
	original := savedCatalogBytes(t, store, "sales")
	peer.publish("sales", jvmOne, "P2", "generation-B")
	for name, body := range map[string][]byte{
		"partial":           []byte(`{"namespace":"sales"`),
		"absent":            nil,
		"wrong generation":  bytes.Replace(peer.state.Load().body, []byte("generation-B"), []byte("generation-other"), 1),
		"wrong version":     bytes.Replace(peer.state.Load().body, []byte(`"P2"`), []byte(`"P1"`), 1),
		"cross-application": bytes.ReplaceAll(peer.state.Load().body, []byte("sales"), []byte("other")),
	} {
		t.Run(name, func(t *testing.T) {
			peer.wireOverride(func(state *catalogPeerState) { state.body = body })
			if _, err := readCatalogPeer(t.Context(), backend, store, "sales"); err == nil {
				t.Fatal("invalid catalog refresh succeeded")
			}
			if !bytes.Equal(savedCatalogBytes(t, store, "sales"), original) {
				t.Fatal("invalid refresh replaced the complete catalog")
			}
		})
	}
	peer.publish("sales", jvmOne, "P2", "generation-B")
	foreign := bytes.ReplaceAll(peer.state.Load().body, []byte("sales"), []byte("other"))
	if err := os.WriteFile(filepath.Join(store.root, "sales.json"), foreign, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.read("sales"); err == nil {
		t.Fatal("wrong namespace already on disk was accepted")
	}
	if _, err := readCatalogPeer(t.Context(), backend, store, "sales"); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(savedCatalogBytes(t, store, "sales"), peer.state.Load().body) {
		t.Fatal("refresh did not replace the foreign file with the current catalog")
	}
	badRoot := filepath.Join(store.root, "not-a-directory")
	if err := os.WriteFile(badRoot, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readCatalogPeer(t.Context(), backend, catalogStore{root: badRoot}, "sales"); err == nil {
		t.Fatal("refresh succeeded when replacement could not be prepared")
	}
	whole, err := os.ReadFile(badRoot)
	if err != nil || string(whole) != "unchanged" {
		t.Fatal("failed preparation modified the existing file")
	}
}
