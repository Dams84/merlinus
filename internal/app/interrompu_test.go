package app

import (
	"testing"

	"github.com/louis49/merlinus/internal/library"
	"github.com/louis49/merlinus/internal/store"
)

// Envoi interrompu : les histoires arrivees sont comptees une seule fois, dans
// l'espace occupe, et annoncees comme deja envoyees.
func TestEnvoiInterrompuCompte(t *testing.T) {
	const Mo = 1 << 20
	mac := boiteVierge(t, "02:00:00:00:61:01")
	b := preparerPublication(t, mac)
	poserArbreLocal(t, mac)
	const h4 = "a0000000-0000-4000-8000-0000000000f4"
	travail := func(ajouts string) {
		t.Helper()
		if err := store.Save(ficTravail(mac), []byte(`[{"uuid":"`+pCat+`","title":"Cat","child":[
			{"uuid":"`+pH1+`","title":"H1"},{"uuid":"`+pH2+`","title":"H2"}`+ajouts+`]}]`)); err != nil {
			t.Fatal(err)
		}
	}
	n3, n4 := `,{"uuid":"`+pH3+`","title":"H3","_new":true}`, `,{"uuid":"`+h4+`","title":"H4","_new":true}`
	travail(n3 + n4)
	for rel, d := range map[string][]byte{
		library.CheminAudio(pH3, "mp3"): contenu("h", 3*Mo),
		library.CheminAudio(h4, "mp3"):  contenu("k", 5*Mo),
		library.CheminIllustration(h4):  contenu("i", 600),
	} {
		if err := store.Save(rel, d); err != nil {
			t.Fatal(err)
		}
	}
	a := NewApp()
	a.majMeta(BoiteMeta{MAC: mac, StockageTotal: 100 * Mo, StockageLibre: 50 * Mo})
	if e := a.EstimationStockage(mac); e.AjoutMo != 8 || e.HistoiresAjout != 2 || e.HistoiresEnvoyees != 0 {
		t.Errorf("avant : %+v", e)
	}

	arreterApres(a, b, pH3+".mp3")
	if err := a.publierEditions(b.connecter(), mac); cleErreur(err) != "err_sync_arretee" {
		t.Fatalf("err = %v", err)
	}
	// Une application redemarree lit la meme chose.
	a = NewApp()
	if e := a.EstimationStockage(mac); e.AjoutMo != 5 || e.RetraitMo != 0 || e.HistoiresAjout != 2 || e.HistoiresEnvoyees != 1 {
		t.Errorf("apres l'arret : %+v", e)
	}
	for _, m := range a.lireRegistre() {
		if memeMAC(m.MAC, mac) && m.StockageLibre != 47*Mo {
			t.Errorf("libre = %d, attendu %d", m.StockageLibre, 47*Mo)
		}
	}
	if r, err := a.ResumerSynchro(mac); err != nil || r.DejaEnvoyees != 1 || len(r.Ajouts) != 2 {
		t.Errorf("resume : %+v, %v", r, err)
	}

	// Ajout envoye puis abandonne : sa place sera liberee.
	travail(n4)
	if e := a.EstimationStockage(mac); e.AjoutMo != 5 || e.RetraitMo != 3 || e.HistoiresEnvoyees != 0 {
		t.Errorf("apres abandon : %+v", e)
	}
	if err := store.Remove(ficTravail(mac)); err != nil { // plus aucune edition
		t.Fatal(err)
	}
	if e := a.EstimationStockage(mac); e.AjoutMo != 0 || e.RetraitMo != 3 {
		t.Errorf("sans edition : %+v", e)
	}
}
