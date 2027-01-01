package app

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func demanderImage() *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	handlerAssets().ServeHTTP(w, httptest.NewRequest("GET", "/imagechoisie?n=1", nil))
	return w
}

func TestImageChoisie(t *testing.T) {
	imageChoisie = ""
	t.Cleanup(func() { imageChoisie = "" })
	if w := demanderImage(); w.Code != 404 {
		t.Fatalf("sans choix : code %d", w.Code)
	}
	png := "\x89PNG\r\n\x1a\nreste"
	c := filepath.Join(t.TempDir(), "photo.png")
	if err := os.WriteFile(c, []byte(png), 0o600); err != nil {
		t.Fatal(err)
	}
	if nom, err := retenirImage(c); err != nil || nom != "photo.png" {
		t.Fatalf("nom %q, err %v", nom, err)
	}
	if w := demanderImage(); w.Code != 200 || w.Body.String() != png || w.Header().Get("Content-Type") != "image/png" {
		t.Errorf("code %d, type %q, %d octets", w.Code, w.Header().Get("Content-Type"), w.Body.Len())
	}
	gros := filepath.Join(t.TempDir(), "gros.png")
	f, err := os.Create(gros)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(tailleMaxImageChoisie + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, err := retenirImage(gros); err == nil || !strings.Contains(err.Error(), "err_perso_trop_gros") {
		t.Errorf("image trop grosse : err %v", err)
	}
	if imageChoisie != c {
		t.Error("une image refusee remplace la precedente")
	}
}

// Le dossier des images et celui des audios sont retenus separement.
func TestDossiersDepartSepares(t *testing.T) {
	viderPerso(t)
	a, b := t.TempDir(), t.TempDir()
	memoriserDossier(ficImport, a)
	memoriserDossier(ficImage, b)
	if dossierDepart(ficImport) != a || dossierDepart(ficImage) != b {
		t.Errorf("audio %q, image %q", dossierDepart(ficImport), dossierDepart(ficImage))
	}
}
