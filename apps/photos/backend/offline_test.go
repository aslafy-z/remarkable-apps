package main

import (
	"net/http"
	"os"
	"testing"
)

func TestOfflineServesTheLastGoodAnswer(t *testing.T) {
	immich := fakeImmich(t, []string{"all"})
	s, ts := newTestServer(t)
	if err := s.saveCredentials(credentials{Server: immich.URL, APIKey: testKey}); err != nil {
		t.Fatal(err)
	}

	_, body := get(t, ts.URL+"/local/months", true)
	online := decodeBody(t, body)
	if online["offline"] != false || online["synced"] == "" || online["total"].(float64) != 3 {
		t.Fatalf("online answer %s", body)
	}

	immich.Close()
	resp, body := get(t, ts.URL+"/local/months", true)
	stored := decodeBody(t, body)
	if resp.StatusCode != http.StatusOK || stored["offline"] != true || stored["synced"] != online["synced"] || stored["total"].(float64) != 3 {
		t.Fatalf("offline answer %d %s", resp.StatusCode, body)
	}
	// Never fetched while online: the error goes through.
	if resp, _ := get(t, ts.URL+"/local/albums", true); resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("albums without a stored copy: %d", resp.StatusCode)
	}

	// Unpairing forgets the stored library.
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/local/unpair", nil)
	req.Header.Set(localHeader, "1")
	if _, err := http.DefaultClient.Do(req); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.offlineDir()); !os.IsNotExist(err) {
		t.Fatalf("offline copies kept after unpairing: %v", err)
	}
}

func TestRefusedKeyIsNotHiddenByOfflineCopy(t *testing.T) {
	immich := fakeImmich(t, []string{"all"})
	s, ts := newTestServer(t)
	s.saveCredentials(credentials{Server: immich.URL, APIKey: testKey})
	get(t, ts.URL+"/local/months", true)
	s.saveCredentials(credentials{Server: immich.URL, APIKey: "revoked"})
	resp, body := get(t, ts.URL+"/local/months", true)
	if resp.StatusCode != http.StatusBadGateway || decodeBody(t, body)["code"] != "refused" {
		t.Fatalf("revoked key: %d %s", resp.StatusCode, body)
	}
}
