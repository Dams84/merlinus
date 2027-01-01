package library

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFormatAudio(t *testing.T) {
	rempli := func(b ...byte) []byte { return append(b, bytes.Repeat([]byte{1}, 50)...) }
	id3 := []byte{'I', 'D', '3', 4, 0, 0, 0, 0, 0, 4, 9, 9, 9, 9}
	cas := map[string]struct {
		data []byte
		veut string
	}{
		"mp3":             {rempli(0xFF, 0xFB, 0x90), "mp3"},
		"mp3 rembourre":   {append(make([]byte, 300), rempli(0xFF, 0xF3, 0x40)...), "mp3"},
		"mp3 etiquete":    {append(id3, rempli(0xFF, 0xFB, 0x90)...), "mp3"},
		"aac":             {rempli(0xFF, 0xF1, 0x50), "aac"},
		"aac etiquete":    {append(id3, rempli(0xFF, 0xF1, 0x50)...), "aac"},
		"mp4":             {append([]byte{0, 0, 0, 32}, "ftypM4A isom"...), "mp4"},
		"page web":        {[]byte("<!DOCTYPE html><html>Identification réseau</html>"), ""},
		"json":            {[]byte(`{"erreur":"expiré"}`), ""},
		"image jpeg":      {rempli(0xFF, 0xD8, 0xFF, 0xE0), ""},
		"vide":            {nil, ""},
		"etiquette seule": {id3, "mp3"},
	}
	for nom, c := range cas {
		if got := formatAudio(c.data); got != c.veut {
			t.Errorf("%s : %q, attendu %q", nom, got, c.veut)
		}
	}
}

// Une page web servie sous un nom .mp3, ou un fichier trop gros, sont refuses.
func TestPreparerEpisodeRefuse(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/i.png":
			_ = png.Encode(w, image.NewRGBA(image.Rect(0, 0, 8, 8)))
		case "/gros.mp3":
			_, _ = w.Write(append([]byte{0xFF, 0xFB, 0x90}, make([]byte, 5000)...))
		default:
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write(bytes.Repeat([]byte("<html>portail</html>"), 100))
		}
	}))
	defer s.Close()
	const u = "b0000000-0000-4000-8000-0000000000aa"
	if _, err := PreparerEpisode(u, s.URL+"/ep.mp3", s.URL+"/i.png"); err == nil || ExtensionAudio(u) != "" {
		t.Errorf("page web acceptee : %v", err)
	}
	defer func(p int64) { plafondTelechargement = p }(plafondTelechargement)
	plafondTelechargement = 4000
	if _, err := PreparerEpisode(u, s.URL+"/gros.mp3", s.URL+"/i.png"); err == nil || !strings.Contains(err.Error(), "trop gros") {
		t.Errorf("fichier trop gros : %v", err)
	}
}
