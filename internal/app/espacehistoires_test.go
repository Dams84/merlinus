package app

import (
	"slices"
	"testing"

	"github.com/louis49/merlinus/internal/playlist"
	"github.com/louis49/merlinus/internal/store"
)

func TestHistoiresSurBoite(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:8a:01")
	sansMedias(t)
	arbre := append(arbreReel(), // une station radio et l'etagere systeme ne comptent pas
		&playlist.Node{UUID: uuidNouvelle, Title: "Radio", Webradio: 1, Children: []*playlist.Node{{UUID: pH3, Title: "Station"}}})
	arbre[1].Children = []*playlist.Node{{UUID: pH1, Title: "H1"}}
	poser(t, map[string][]byte{
		ficArbre(mac):                           enJSON(t, arbre),
		ficTailles(mac):                         []byte(`{"` + pH1 + `.mp3":3000,"` + pH1 + `.jpg":500}`),
		dirSauvegarde(mac) + "/" + pH1 + ".mp3": contenu("m", 3000),
	})
	l, err := NewApp().HistoiresSurBoite(mac)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(l, []HistoireSurBoite{{pH1, 3500, true}, {pH2, 0, false}}) {
		t.Errorf("histoires = %+v", l)
	}
}

func TestHistoiresSurBoiteSansArbre(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:8a:02")
	if _, err := NewApp().HistoiresSurBoite(mac); cleErreur(err) != "err_espace_histoires" {
		t.Errorf("erreur = %v", err)
	}
}

// Une serie entiere et une histoire retirees d'un coup, telles que la fenetre
// "Liberer de l'espace" les marque : leurs fichiers quittent la boite, le reste
// n'est pas touche.
func TestPublierRetraitsGroupes(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:8a:03")
	sansMedias(t)
	b := preparerPublication(t, mac)
	serie := uuidNouvelle
	arbre := arbreReel()
	arbre[0].Children = append(arbre[0].Children, &playlist.Node{UUID: serie, Title: "Serie", Children: []*playlist.Node{{UUID: pH3, Title: "H3"}}})
	b.poserPlaylist(arbre)
	b.fichiers[pH3+".mp3"], b.fichiers[serie+".jpg"] = contenu("h", 4000), contenu("s", 500)
	if err := store.Save(ficTravail(mac), []byte(`[{"uuid":"`+pCat+`","title":"Cat","child":[
		{"uuid":"`+pH1+`","title":"H1"},{"uuid":"`+pH2+`","title":"H2","_rem":true},
		{"uuid":"`+serie+`","title":"Serie","_rem":true,"child":[{"uuid":"`+pH3+`","title":"H3"}]}]}]`)); err != nil {
		t.Fatal(err)
	}
	if err := NewApp().publierEditions(b.connecter(), mac); err != nil {
		t.Fatal(err)
	}
	if f := playlist.Feuilles(b.arbreAdopte()); !f[pH1] || f[pH2] || f[pH3] {
		t.Errorf("histoires sur la boite = %v", f)
	}
	for _, n := range []string{pH2 + ".mp3", pH2 + ".jpg", pH3 + ".mp3", serie + ".jpg"} {
		if b.fichiers[n] != nil {
			t.Errorf("%s encore sur la boite", n)
		}
	}
	if b.fichiers[pH1+".mp3"] == nil || b.fichiers[pCat+".jpg"] == nil {
		t.Error("un fichier garde a ete efface")
	}
}
