package app

import (
	"slices"
	"testing"
	"time"

	"github.com/louis49/merlinus/internal/library"
	"github.com/louis49/merlinus/internal/playlist"
	"github.com/louis49/merlinus/internal/store"
)

// poserArbreLocal : l'arbre de la boite en cache, comme apres une relecture.
func poserArbreLocal(t *testing.T, mac string) {
	t.Helper()
	d, err := playlist.SerialiserBoite(arbreReel())
	if err == nil {
		err = store.Save(ficArbre(mac), d)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestResumerSynchro(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:5f:01")
	preparerPublication(t, mac)
	poserArbreLocal(t, mac)
	if err := store.Save(ficTailles(mac), []byte(`{"`+pH2+`.mp3":3000,"`+pH2+`.jpg":500}`)); err != nil {
		t.Fatal(err)
	}
	r, err := NewApp().ResumerSynchro(mac)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.Ajouts, []HistoireResume{{"H3", "Cat", 4600}}) || !slices.Equal(r.Retraits, []HistoireResume{{"H2", "Cat", 3500}}) {
		t.Errorf("ajouts %+v, retraits %+v", r.Ajouts, r.Retraits)
	}
	if r.OctetsEnvoi != 4600 || r.DureeSecondes != 0 {
		t.Errorf("envoi %d octets, duree %d", r.OctetsEnvoi, r.DureeSecondes)
	}
	if r.Renommages+r.DossiersAjoutes+r.DossiersRetires+r.Illustrations != 0 || r.Deplacements || r.Radios || r.Menage {
		t.Errorf("autres changements inattendus : %+v", r)
	}

	// Renommage, ordre inverse, nouvelle categorie et image changee.
	travail := `[{"uuid":"` + uuidNouvelle + `","title":"Neuve","_new":true,"child":[]},
		{"uuid":"` + pCat + `","title":"Cat","_titre":"Renommee","_img":"` + dataURL(t, "png", 8, 8) + `","child":[{"uuid":"` + pH2 + `","title":"H2"},{"uuid":"` + pH1 + `","title":"H1"}]}]`
	if err := store.Save(ficTravail(mac), []byte(travail)); err != nil {
		t.Fatal(err)
	}
	r, err = NewApp().ResumerSynchro(mac)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Ajouts)+len(r.Retraits) != 0 || r.Renommages != 1 || r.DossiersAjoutes != 1 || r.Illustrations != 1 || !r.Deplacements {
		t.Errorf("autres changements = %+v", r)
	}
}

const uuidNouvelle = "a0000000-0000-4000-8000-0000000000aa"

// Histoire ajoutee dont l'image a ete choisie dans l'arbre : son audio compte
// quand meme dans la taille a envoyer.
func TestResumeAjoutAvecImageChoisie(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:5f:07")
	preparerPublication(t, mac)
	poserArbreLocal(t, mac)
	travail := `[{"uuid":"` + pCat + `","title":"Cat","child":[{"uuid":"` + pH1 + `","title":"H1"},{"uuid":"` + pH2 + `","title":"H2"},
		{"uuid":"` + pH3 + `","title":"H3","_new":true,"_img":"` + dataURL(t, "png", 8, 8) + `"}]}]`
	if err := store.Save(ficTravail(mac), []byte(travail)); err != nil {
		t.Fatal(err)
	}
	r, err := NewApp().ResumerSynchro(mac)
	if err != nil || r.OctetsEnvoi <= 4000 || len(r.Ajouts) != 1 || r.Illustrations != 0 {
		t.Errorf("resume = %+v, err %v", r, err)
	}
}

// Duree : inconnue sans mesure, deduite du dernier debit ensuite, et sans
// compter ce qui est deja sur la boite.
func TestResumeDuree(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:5f:02")
	preparerPublication(t, mac)
	poserArbreLocal(t, mac)
	if err := store.Save(library.CheminAudio(pH3, "mp3"), make([]byte, 6_000_000)); err != nil {
		t.Fatal(err)
	}
	a := NewApp()
	if r, err := a.ResumerSynchro(mac); err != nil || r.DureeSecondes != -1 {
		t.Errorf("sans mesure : duree %d, err %v", r.DureeSecondes, err)
	}
	noterDebit(mac, 100, time.Second) // trop peu pour mesurer
	if d := lireDebit(mac); d != 0 {
		t.Errorf("debit retenu sur 100 octets : %f", d)
	}
	noterDebit(mac, 2_000_000, 20*time.Second)
	if r, _ := a.ResumerSynchro(mac); r.DureeSecondes != 60 {
		t.Errorf("duree %d s, attendu 60", r.DureeSecondes)
	}
	if err := store.Save(ficTailles(mac), []byte(`{"`+pH3+`.mp3":6000000}`)); err != nil {
		t.Fatal(err)
	}
	if r, _ := a.ResumerSynchro(mac); r.OctetsEnvoi != 600 || r.DureeSecondes != 0 {
		t.Errorf("apres arret : envoi %d, duree %d", r.OctetsEnvoi, r.DureeSecondes)
	}
}

// arreterApres demande l'arret des que la boite a recu le premier fichier.
func arreterApres(a *App, b *fausseBoite, nom string) {
	b.surUpload = func(n string) {
		if n == nom {
			a.ArreterSynchro()
		}
	}
}

// L'arret laisse la liste de la boite intacte, garde les editions, et la reprise
// ne renvoie pas le fichier deja passe.
func TestArretSynchroPuisReprise(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:5f:03")
	b := preparerPublication(t, mac)
	avant := b.fichiers["pl_enc.bin"]
	a := NewApp()
	arreterApres(a, b, pH3+".mp3")
	if err := a.publierEditions(b.connecter(), mac); err == nil || cleErreur(err) != "err_sync_arretee" {
		t.Fatalf("err = %v", err)
	}
	if got := b.operations("upload "); !slices.Equal(got, []string{"upload " + pH3 + ".mp3"}) {
		t.Errorf("envois = %v", got)
	}
	if !slices.Equal(b.fichiers["pl_enc.bin"], avant) || len(b.operations("get check_playlist.cmd"))+len(b.operations("suppr ")) != 0 {
		t.Error("la liste de la boite a change, ou des fichiers ont ete effaces")
	}
	if !store.Has(ficTravail(mac)) || !a.EditionsEnAttente(mac) {
		t.Error("editions perdues")
	}

	b.surUpload = nil
	a.arretSync.Store(false) // fait par PublierEditions
	if err := a.publierEditions(b.connecter(), mac); err != nil {
		t.Fatal(err)
	}
	if n := len(b.operations("upload " + pH3 + ".mp3")); n != 1 {
		t.Errorf("audio envoye %d fois", n)
	}
	if _, ok := b.fichiers[pH3+".mp3"]; !ok || a.EffacementsEnAttente(mac) {
		t.Error("audio ajoute efface, ou menage encore en attente")
	}
}

// Ajout envoye puis abandonne apres un arret : la synchronisation suivante
// l'efface de la carte, qu'aucune liste ne reference.
func TestArretPuisAbandonEffaceLesEnvois(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:5f:04")
	b := preparerPublication(t, mac)
	poserArbreLocal(t, mac)
	a := NewApp()
	arreterApres(a, b, pH3+".mp3")
	if err := a.publierEditions(b.connecter(), mac); cleErreur(err) != "err_sync_arretee" {
		t.Fatalf("err = %v", err)
	}
	b.surUpload = nil
	a.arretSync.Store(false)
	travail := `[{"uuid":"` + pCat + `","title":"Cat","child":[{"uuid":"` + pH1 + `","title":"H1"},{"uuid":"` + pH2 + `","title":"H2"}]}]`
	if err := store.Save(ficTravail(mac), []byte(travail)); err != nil {
		t.Fatal(err)
	}
	if r, err := a.ResumerSynchro(mac); err != nil || !r.Menage || !a.EditionsEnAttente(mac) {
		t.Errorf("menage non annonce : %+v, %v", r, err)
	}
	if err := a.publierEditions(b.connecter(), mac); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.fichiers[pH3+".mp3"]; ok {
		t.Error("audio abandonne encore sur la carte")
	}
	for _, u := range []string{pH1, pH2} {
		if _, ok := b.fichiers[u+".mp3"]; !ok {
			t.Errorf("audio de %s efface a tort", u)
		}
	}
}

// Une fois la nouvelle liste partie, l'arret n'a plus d'effet.
func TestArretTropTardif(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:5f:05")
	b := preparerPublication(t, mac)
	a := NewApp()
	arreterApres(a, b, "pl_enc.bin")
	if err := a.publierEditions(b.connecter(), mac); err != nil {
		t.Fatal(err)
	}
	if f := playlist.Feuilles(b.arbreAdopte()); !f[pH3] || f[pH2] {
		t.Errorf("feuilles = %v", f)
	}
}

// Sans arbre en cache, le resume echoue clairement (l'IHM propose quand meme de
// synchroniser).
func TestResumeSansArbre(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:5f:06")
	if _, err := NewApp().ResumerSynchro(mac); cleErreur(err) != "err_resume" {
		t.Errorf("err = %v", err)
	}
}
