package app

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/louis49/merlinus/internal/store"
)

// Le bouton Synchroniser ne s'active que si une publication changerait quelque
// chose : un etat d'affichage (_open) ne compte pas, une vraie edition si.
func TestEditionsEnAttente(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:5f:01")
	reel, _ := json.Marshal(arbreReel())
	if err := store.Save(ficArbre(mac), reel); err != nil {
		t.Fatal(err)
	}
	a := NewApp()
	cas := []struct {
		nom     string
		travail string // "" : pas de travail
		attendu bool
	}{
		{"aucun travail", "", false},
		{"travail identique, noeud ouvert", `[{"uuid":"` + pCat + `","title":"Cat","_open":true,"child":[
			{"uuid":"` + pH1 + `","title":"H1"},{"uuid":"` + pH2 + `","title":"H2"}]}]`, false},
		{"renommage", `[{"uuid":"` + pCat + `","title":"Cat renommee","child":[
			{"uuid":"` + pH1 + `","title":"H1"},{"uuid":"` + pH2 + `","title":"H2"}]}]`, true},
		{"ordre", `[{"uuid":"` + pCat + `","title":"Cat","child":[
			{"uuid":"` + pH2 + `","title":"H2"},{"uuid":"` + pH1 + `","title":"H1"}]}]`, true},
		{"retrait", `[{"uuid":"` + pCat + `","title":"Cat","child":[
			{"uuid":"` + pH1 + `","title":"H1"},{"uuid":"` + pH2 + `","title":"H2","_rem":true}]}]`, true},
		{"ajout", `[{"uuid":"` + pCat + `","title":"Cat","child":[
			{"uuid":"` + pH1 + `","title":"H1"},{"uuid":"` + pH2 + `","title":"H2"},{"uuid":"` + pH3 + `","title":"H3","_new":true}]}]`, true},
		{"preparation refusee (anti-wipe) : la publication dira pourquoi", `[{"uuid":"` + pCat + `","title":"Cat","child":[
			{"uuid":"` + pH1 + `","title":"H1"}]}]`, true},
	}
	for _, c := range cas {
		if c.travail == "" {
			_ = store.Remove(ficTravail(mac))
		} else if err := store.Save(ficTravail(mac), []byte(c.travail)); err != nil {
			t.Fatal(err)
		}
		if got := a.EditionsEnAttente(mac); got != c.attendu {
			t.Errorf("%s : %v, attendu %v", c.nom, got, c.attendu)
		}
	}
}

// Une image ou un titre change sur un contenu deja sur la boite est a
// synchroniser, et l'IHM doit pouvoir le montrer ; un ajout ou un retrait garde
// son propre etat.
func TestEtatsBoiteModifies(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:5f:02")
	reel, _ := json.Marshal(arbreReel())
	if err := store.Save(ficArbre(mac), reel); err != nil {
		t.Fatal(err)
	}
	const img = `"_img":"data:image/jpeg;base64,AA=="`
	cas := []struct {
		nom, travail string
		attendu      []string
	}{
		{"rien", `[{"uuid":"` + pCat + `","title":"Cat","_titre":"Cat","child":[{"uuid":"` + pH1 + `","title":"H1"},{"uuid":"` + pH2 + `","title":"H2"}]}]`, []string{}},
		{"image d'une histoire", `[{"uuid":"` + pCat + `","title":"Cat","child":[{"uuid":"` + pH1 + `","title":"H1",` + img + `},{"uuid":"` + pH2 + `","title":"H2"}]}]`, []string{pH1}},
		{"image d'un dossier, titre d'une histoire", `[{"uuid":"` + pCat + `","title":"Cat",` + img + `,"child":[{"uuid":"` + pH1 + `","title":"H1"},{"uuid":"` + pH2 + `","title":"H2","_titre":"Deux"}]}]`, []string{pCat, pH2}},
		{"ajout et retrait avec image", `[{"uuid":"` + pCat + `","title":"Cat","child":[{"uuid":"` + pH1 + `","title":"H1","_rem":true,` + img + `},{"uuid":"` + pH3 + `","title":"H3","_new":true,` + img + `}]}]`, []string{}},
	}
	for _, c := range cas {
		if err := store.Save(ficTravail(mac), []byte(c.travail)); err != nil {
			t.Fatal(err)
		}
		if got := NewApp().EtatsBoite(mac).Modifies; !slices.Equal(got, c.attendu) {
			t.Errorf("%s : modifies = %v, attendu %v", c.nom, got, c.attendu)
		}
	}
}
