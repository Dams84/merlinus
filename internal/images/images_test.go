package images

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNettoyer(t *testing.T) {
	for entree, attendu := range map[string]string{
		"03 - Tchoupi à la plage.mp3":                "Tchoupi à la plage",
		"01 Petit Ours Brun":                         "Petit Ours Brun",
		"12. Le loup":                                "Le loup",
		"3 petits cochons":                           "3 petits cochons",
		"101 dalmatiens":                             "101 dalmatiens",
		"20 000 lieues sous les mers":                "20 000 lieues sous les mers",
		"P'tit Loup · l'intégrale des histoires.mp3": "P'tit Loup l'intégrale des histoires",
		"Tchoupi_fait_du_poney [audio] (2019)":       "Tchoupi fait du poney",
		"(Sans titre)":                               "Sans titre",
		"Peter Pan - Partie 1":                       "Peter Pan Partie 1",
		"  ":                                         "",
	} {
		if r := Nettoyer(entree); r != attendu {
			t.Errorf("%q -> %q, attendu %q", entree, r, attendu)
		}
	}
}

func TestNoter(t *testing.T) {
	for _, c := range []struct {
		titre, candidat, detail string
		sur                     bool
	}{
		{"Tchoupi à la plage", "T'choupi à la plage", "Thierry Courtin", true},
		{"T’choupi a la plage", "Tchoupi à la plage", "", true},
		{"P'tit Loup va à l'école", "Petit Loup va à l’école", "", true},
		{"P'tit Loup va à l'école", "P'tit Loup aime sa maman", "", false},
		{"e\u0301cole des loisirs", "École des loisirs", "", true}, // accent decompose (Mac)
		{"Tchoupi à la plage", "La plage", "Jazz", false},
		{"Petit Ours Brun joue dehors", "Petit Ours Brun joue", "", false}, // il manque un mot
		{"P'tit Loup a peur de l'orage", "P'tit Loup a peur du noir", "P'tit Loup", false},
		{"P'tit Loup · l'intégrale des histoires", "P'tit Loup fête Noël", "P'tit Loup", true},
		{"Cendrillon", "Cendrillon", "Téléphone", false}, // un seul mot : ambigu
		{"La reine des neiges", "Chansons", "Reine Neiges", true},
	} {
		x := Candidat{Titre: c.candidat, Detail: c.detail}
		noter(&x, motsImportants(Nettoyer(c.titre)))
		if x.Sur != c.sur {
			t.Errorf("%q / %q : sur=%v (note %d)", c.titre, c.candidat, x.Sur, x.note)
		}
	}
}

// faux serveur des deux API ; note les requetes recues.
func faux(t *testing.T, repond func(chemin, q, media string) string) (*Client, *[]string) {
	t.Helper()
	var vues []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query()
		terme := v.Get("q") + v.Get("term")
		vues = append(vues, strings.Trim(r.URL.Path+" "+v.Get("media")+" "+terme, "/"))
		rep := repond(r.URL.Path, terme, v.Get("media"))
		if rep == "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		fmt.Fprint(w, rep)
	}))
	t.Cleanup(s.Close)
	return &Client{HTTP: s.Client(), Deezer: s.URL + "/dz", ITunes: s.URL + "/it"}, &vues
}

func piste(titre, album, md5 string) string {
	return fmt.Sprintf(`{"title":%q,"explicit_lyrics":false,"artist":{"name":"T'choupi"},"album":{"title":%q,"cover_big":"https://img/%s","md5_image":%q}}`, titre, album, md5, md5)
}

func TestChercherEnLotArreteAuPremierSur(t *testing.T) {
	c, vues := faux(t, func(string, string, string) string {
		return `{"data":[` + piste("Autre chose", "Divers", "a") + `,` + piste("Une plage", "Divers", "c") + `,` + piste("T'choupi à la plage", "Best of T'choupi", "d") + `,` + piste("T'choupi à la plage", "À la plage avec T'choupi", "b") + `,` +
			piste("T'choupi à la plage (suite)", "À la plage avec T'choupi", "b") + `,` + piste("T'choupi à la plage", "Sans pochette", "") + `]}`
	})
	l, _, err := c.Chercher("01 - Tchoupi à la plage.mp3", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(l) != 4 || l[0].Image != "https://img/b" || !l[0].Sur || l[3].Sur {
		t.Errorf("candidats = %+v", l)
	}
	if len(*vues) != 1 {
		t.Errorf("requetes = %q, attendu Deezer seul", *vues)
	}
}

func TestChercherCompletInterrogeTout(t *testing.T) {
	c, vues := faux(t, func(chemin, _, media string) string {
		if chemin == "/dz/search" {
			return `{"data":[]}`
		}
		if media == "ebook" {
			return `{"results":[{"trackName":"T'choupi à la plage","artistName":"Thierry Courtin","artworkUrl100":"https://is1/x/100x100bb.jpg"},
				{"trackName":"Tchoupi à la plage","artworkUrl100":"https://is1/y/100x100bb.jpg","trackExplicitness":"explicit"}]}`
		}
		return `{"results":[]}`
	})
	l, _, err := c.Chercher("Tchoupi à la plage", "", true)
	if err != nil || len(l) != 1 || l[0].Image != "https://is1/x/600x600bb.jpg" || !l[0].Sur || l[0].Source != "iTunes" {
		t.Errorf("candidats = %+v, err = %v", l, err)
	}
	if len(*vues) != 4 {
		t.Errorf("requetes = %q", *vues)
	}
}

// Sans resultat sur : l'album du fichier, puis le debut du titre (le heros).
func TestChercherReplis(t *testing.T) {
	c, vues := faux(t, func(chemin, q, _ string) string {
		if q == "petit loup" {
			return `{"data":[` + piste("P'tit Loup", "P'tit Loup", "z") + `]}`
		}
		return `{"data":[],"results":[]}`
	})
	l, _, err := c.Chercher("P'tit Loup range tout", "Mes albums", false)
	if err != nil || len(l) != 1 || l[0].Sur {
		t.Errorf("candidats = %+v, err = %v", l, err)
	}
	if v := strings.Join(*vues, "|"); !strings.Contains(v, "Mes albums") || !strings.HasSuffix(v, "petit loup") {
		t.Errorf("requetes = %q", v)
	}
}

func TestChercherPannes(t *testing.T) {
	// Deezer limite (erreur en HTTP 200), iTunes repond.
	c, _ := faux(t, func(chemin, _, _ string) string {
		if chemin == "/dz/search" {
			return `{"error":{"type":"Exception","message":"Quota limit exceeded","code":4}}`
		}
		return `{"results":[{"trackName":"Le loup vert","artworkUrl100":"https://is1/x/100x100bb.jpg"}]}`
	})
	if l, _, err := c.Chercher("Le loup vert", "", false); err != nil || len(l) != 1 {
		t.Errorf("une source en panne : %+v, %v", l, err)
	}
	// Tout en panne : une erreur, pas une liste vide.
	c, _ = faux(t, func(string, string, string) string { return "" })
	if l, _, err := c.Chercher("Le loup vert", "", false); err == nil {
		t.Errorf("tout en panne : %+v sans erreur", l)
	}
}

func TestDebit(t *testing.T) {
	d := debit{max: 2, periode: 80 * time.Millisecond}
	debut := time.Now()
	d.attendre()
	d.attendre()
	if e := time.Since(debut); e > 40*time.Millisecond {
		t.Errorf("les premiers appels ont attendu %v", e)
	}
	d.attendre()
	if e := time.Since(debut); e < 75*time.Millisecond {
		t.Errorf("3e appel apres %v, attendu une periode", e)
	}
}

// En lot, un refus d'iTunes est reessaye une fois apres une pause.
func TestITunesPatient(t *testing.T) {
	refus := 1
	c, _ := faux(t, func(chemin, _, _ string) string {
		if chemin == "/dz/search" {
			return `{"data":[]}`
		}
		if refus--; refus >= 0 {
			return ""
		}
		return `{"results":[{"trackName":"Le loup vert","artworkUrl100":"https://is1/x/100x100bb.jpg"}]}`
	})
	l, incomplet, err := c.Chercher("Le loup vert", "", false)
	if err != nil || incomplet || len(l) != 1 {
		t.Errorf("%+v, incomplet=%v, %v", l, incomplet, err)
	}
}

// Deux mots dans un catalogue de musique : sur seulement si l'artiste convient.
func TestDeuxMotsDeezer(t *testing.T) {
	mots := motsImportants("Mimi Cracra")
	for detail, sur := range map[string]bool{"DJ Potache": false, "Mimi Cracra": true} {
		x := Candidat{Titre: "Mimi Cracra", Detail: detail, Source: "Deezer"}
		if noter(&x, mots); x.Sur != sur {
			t.Errorf("artiste %q : sur=%v", detail, x.Sur)
		}
	}
}
