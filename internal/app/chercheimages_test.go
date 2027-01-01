package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/louis49/merlinus/internal/images"
	"github.com/louis49/merlinus/internal/library"
	"github.com/louis49/merlinus/internal/store"
)

func TestChercherImagesPerso(t *testing.T) {
	panne := false
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if panne {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		fmt.Fprint(w, `{"data":[{"title":"Tchoupi jardine","artist":{"name":"Tchoupi"},"album":{"title":"T","cover_big":"https://img/1","md5_image":"1"}}]}`)
	}))
	defer s.Close()
	avant := clientImages
	clientImages = &images.Client{HTTP: s.Client(), Deezer: s.URL, ITunes: s.URL}
	defer func() { clientImages = avant }()

	a := &App{}
	if err := a.ecrirePerso([]HistoirePerso{{UUID: "img-1", Titre: "02 - Tchoupi jardine", Ext: "mp3"}}); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Remove(ficPerso); _ = store.Remove(ficPersoSecours) }()
	// MP3 avec une image integree : ID3v2.3, un cadre APIC de 16 octets.
	corps := "\x00image/png\x00\x03\x00PNG"
	tag := "ID3\x03\x00\x00\x00\x00\x00" + string(rune(10+len(corps))) + "APIC\x00\x00\x00" + string(rune(len(corps))) + "\x00\x00" + corps
	if err := store.Save(library.CheminAudio("img-1", "mp3"), []byte(tag)); err != nil {
		t.Fatal(err)
	}

	r, err := a.ChercherImagesPerso("img-1", "", false)
	if err != nil || r.Terme != "Tchoupi jardine" || len(r.Candidats) != 1 || !r.Candidats[0].Sur || !r.Garder {
		t.Errorf("resultat = %+v, err = %v", r, err)
	}
	if _, err := a.ChercherImagesPerso("../x", "", false); err == nil {
		t.Error("uuid invalide accepte")
	}
	panne = true
	if _, err := a.ChercherImagesPerso("img-1", "autre titre", true); err == nil || !strings.Contains(err.Error(), "err_images_recherche") {
		t.Errorf("panne : %v", err)
	}
}
