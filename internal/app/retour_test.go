package app

// Revenir a une sauvegarde : preparation de l'arbre de travail, annulation, et
// aller-retour complet contre la fausse boite.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/color"
	"testing"

	"github.com/louis49/merlinus/internal/library"
	"github.com/louis49/merlinus/internal/playlist"
	"github.com/louis49/merlinus/internal/store"
)

const pCat2 = "a0000000-0000-4000-8000-000000000021"

func poser(t *testing.T, fichiers map[string][]byte) {
	t.Helper()
	for f, d := range fichiers {
		if err := store.Save(f, d); err != nil {
			t.Fatal(err)
		}
	}
}

func enJSON(t *testing.T, v any) []byte {
	t.Helper()
	d, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func noeud(u, titre string, enfants ...*playlist.Node) *playlist.Node {
	return &playlist.Node{UUID: u, Title: titre, Children: enfants}
}
func dossier(u, titre string, enfants ...*playlist.Node) *playlist.Node {
	n := noeud(u, titre, enfants...)
	if n.Children == nil {
		n.Children = []*playlist.Node{}
	}
	return n
}
func favoris() *playlist.Node {
	n := dossier(pFav, "Merlin_favorite")
	n.Favorite = 1
	return n
}

// sansMedias vide la bibliotheque des medias de test (partagee entre les tests).
func sansMedias(t *testing.T) {
	t.Helper()
	for _, u := range []string{pCat, pCat2, pPerso, pH1, pH2, pH3} {
		if err := library.SupprimerMedia(u); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPreparerRetour(t *testing.T) {
	radio := dossier(pPerso, "Radio")
	radio.Webradio = 1
	actuel := func() []*playlist.Node {
		return []*playlist.Node{dossier(pCat, "Cat", noeud(pH1, "H1")), radio, favoris()}
	}
	cas := []struct {
		nom      string
		cible    []*playlist.Node
		reel     []*playlist.Node
		audios   []string // audio en bibliotheque
		origine  []string // audio dans la sauvegarde complete seulement
		attendu  string
		perdues  int
		gardees  int
		ajouts   int
		retraits int
	}{
		{nom: "histoire retiree depuis, audio sur le PC", audios: []string{pH2},
			cible: []*playlist.Node{dossier(pCat, "Cat", noeud(pH1, "H1"), noeud(pH2, "H2"))}, reel: actuel(),
			attendu: "Cat[H1 H2] Radio[]", ajouts: 1},
		{nom: "audio dans la sauvegarde complete", origine: []string{pH2},
			cible: []*playlist.Node{dossier(pCat, "Cat", noeud(pH1, "H1"), noeud(pH2, "H2"))}, reel: actuel(),
			attendu: "Cat[H1 H2] Radio[]", ajouts: 1},
		{nom: "audio perdu, dossier devenu inutile",
			cible: []*playlist.Node{dossier(pCat, "Cat", noeud(pH1, "H1")), dossier(pCat2, "Vieux", noeud(pH2, "H2"))}, reel: actuel(),
			attendu: "Cat[H1] Radio[]", perdues: 1},
		{nom: "ajout depuis, audio sur le PC", audios: []string{pH3},
			cible:   []*playlist.Node{dossier(pCat, "Cat", noeud(pH1, "H1"))},
			reel:    []*playlist.Node{dossier(pCat, "Cat", noeud(pH1, "H1"), noeud(pH3, "H3")), favoris()},
			attendu: "Cat[H1 -H3]", retraits: 1},
		{nom: "ajout officiel depuis, audio sur la boite seulement",
			cible:   []*playlist.Node{dossier(pCat, "Cat", noeud(pH1, "H1"))},
			reel:    []*playlist.Node{dossier(pCat, "Cat", noeud(pH1, "H1")), dossier(pCat2, "Neuf", noeud(pH3, "H3")), favoris()},
			attendu: "Cat[H1] Neuf[H3]", gardees: 1},
		{nom: "dossier cree depuis, avec un ajout et une histoire deplacee", audios: []string{pH3},
			cible:   []*playlist.Node{dossier(pCat, "Cat", noeud(pH1, "H1"), noeud(pH2, "H2"))},
			reel:    []*playlist.Node{dossier(pCat, "Cat", noeud(pH1, "H1")), dossier(pCat2, "Neuf", noeud(pH2, "H2"), noeud(pH3, "H3")), favoris()},
			attendu: "Cat[H1 H2] -Neuf[H3]", retraits: 1},
		{nom: "titre et ordre",
			cible:   []*playlist.Node{dossier(pCat, "Ancien nom", noeud(pH2, "H2"), noeud(pH1, "H1"))},
			reel:    arbreReel(),
			attendu: "Ancien nom[H2 H1]"},
	}
	for i, tc := range cas {
		t.Run(tc.nom, func(t *testing.T) {
			mac := boiteVierge(t, fmt.Sprintf("02:00:00:00:7a:%02x", i+1))
			sansMedias(t)
			for _, u := range tc.audios {
				poser(t, map[string][]byte{library.CheminAudio(u, "mp3"): contenu("h", 2000), library.CheminIllustration(u): contenu("i", 50)})
			}
			for _, u := range tc.origine {
				poser(t, map[string][]byte{dirSauvegarde(mac) + "/" + u + ".mp3": contenu("h", 2000), dirSauvegarde(mac) + "/" + u + ".jpg": contenu("i", 50)})
			}
			r := preparerRetour(mac, append(tc.cible, favoris()), tc.reel)
			if got := dessin(r.travail); got != tc.attendu {
				t.Errorf("travail = %s, attendu %s", got, tc.attendu)
			}
			if len(r.perdues) != tc.perdues || len(r.gardees) != tc.gardees || r.ajouts != tc.ajouts || r.retraits != tc.retraits {
				t.Errorf("perdues=%v gardees=%v ajouts=%d retraits=%d", r.perdues, r.gardees, r.ajouts, r.retraits)
			}
			// Toujours publiable : l'anti-wipe et les autres garde-fous passent.
			if _, err := preparerArbre(tc.reel, enJSON(t, r.travail)); err != nil {
				t.Errorf("arbre refuse a la publication : %v", err)
			}
		})
	}
}

// Les sauvegardes portent le titre raccourci pour la boite : ce n'est pas un
// renommage.
func TestPreparerRetourTitreRaccourci(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:7a:20")
	long := string(bytes.Repeat([]byte("titre "), 20))
	r := preparerRetour(mac, []*playlist.Node{dossier(pCat, playlist.TitreBoite(long), noeud(pH1, "H1"))},
		[]*playlist.Node{dossier(pCat, long, noeud(pH1, "H1")), favoris()})
	if w := r.travail[0]; w.Title != long || w.Titre != nil {
		t.Errorf("titre = %q, renommage = %v", w.Title, w.Titre)
	}
}

// Aller-retour complet : synchroniser un ajout et un retrait, revenir avant,
// synchroniser, puis revenir apres.
func TestRevenirSauvegardeAllerRetour(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:7b:01")
	sansMedias(t)
	b := preparerPublication(t, mac)
	a := NewApp()
	poser(t, map[string][]byte{
		ficArbre(mac): enJSON(t, arbreReel()),
		// H2, retiree par cette synchro, n'est plus que dans la sauvegarde complete.
		dirSauvegarde(mac) + "/" + pH2 + ".mp3": contenu("m", 3000),
		dirSauvegarde(mac) + "/" + pH2 + ".jpg": contenu("j", 500),
	})
	if err := a.publierEditions(b.connecter(), mac); err != nil {
		t.Fatal(err)
	}
	l, err := a.ListerSauvegardes(mac)
	if err != nil || len(l) != 2 || !l[0].Actuelle || l[1].Actuelle || l[1].Ajouts != 1 || l[1].Retraits != 1 || l[1].Histoires != 2 {
		t.Fatalf("sauvegardes = %+v (%v)", l, err)
	}

	avant := l[1].ID
	ap, err := a.ApercevoirRetour(mac, avant)
	if err != nil || len(ap.Ajouts) != 1 || ap.Ajouts[0].Titre != "H2" || ap.Ajouts[0].Octets != 3500 || len(ap.Retraits) != 1 || ap.Editions {
		t.Fatalf("apercu = %+v (%v)", ap, err)
	}
	if store.Has(ficTravail(mac)) || library.ExtensionAudio(pH2) != "" {
		t.Error("l'apercu a ecrit quelque chose")
	}
	b.journal = nil
	if err := a.RevenirSauvegarde(mac, avant, nil); err != nil {
		t.Fatal(err)
	}
	if len(b.journal) != 0 {
		t.Errorf("boite touchee avant la synchronisation : %v", b.journal)
	}
	if !a.EditionsEnAttente(mac) || !a.RetourEnAttente(mac) {
		t.Error("retour non propose a la synchronisation")
	}
	if err := a.publierEditions(b.connecter(), mac); err != nil {
		t.Fatal(err)
	}
	if f := playlist.Feuilles(b.arbreAdopte()); !f[pH1] || !f[pH2] || f[pH3] {
		t.Errorf("histoires sur la boite = %v", f)
	}
	if !bytes.Equal(b.fichiers[pH2+".mp3"], contenu("m", 3000)) || b.fichiers[pH2+".jpg"] == nil {
		t.Error("medias de l'histoire remise absents de la boite")
	}
	if a.RetourEnAttente(mac) || store.Has(ficAvantRetour(mac)) {
		t.Error("annulation encore proposee apres la synchronisation")
	}

	// L'audio de H3, retiree, survit au menage : on peut revenir dans l'autre sens.
	a.modifierRegistre(func([]BoiteMeta) []BoiteMeta { return []BoiteMeta{{MAC: mac}} })
	if _, _, err := purgerBibliotheque(); err != nil {
		t.Fatal(err)
	}
	if err := a.RevenirSauvegarde(mac, l[0].ID, nil); err != nil {
		t.Fatal(err)
	}
	if err := a.publierEditions(b.connecter(), mac); err != nil {
		t.Fatal(err)
	}
	if f := playlist.Feuilles(b.arbreAdopte()); !f[pH1] || f[pH2] || !f[pH3] || b.fichiers[pH3+".mp3"] == nil {
		t.Errorf("histoires sur la boite = %v", f)
	}
}

// Annuler rend les modifications en attente, meme apres deux retours de suite.
func TestAnnulerRetour(t *testing.T) {
	for i, travail := range []string{"", `[{"uuid":"` + pCat + `","title":"Cat","_titre":"En cours","_open":true,"child":[]}]`} {
		mac := boiteVierge(t, fmt.Sprintf("02:00:00:00:7c:%02x", i+1))
		sansMedias(t)
		a := NewApp()
		poser(t, map[string][]byte{
			ficArbre(mac): enJSON(t, arbreReel()),
			dirBackups(mac) + "/20260101-100000.json": enJSON(t, []*playlist.Node{dossier(pCat, "Un", noeud(pH1, "H1"))}),
			dirBackups(mac) + "/20260102-100000.json": enJSON(t, []*playlist.Node{dossier(pCat, "Deux", noeud(pH1, "H1"))}),
		})
		if travail != "" {
			poser(t, map[string][]byte{ficTravail(mac): []byte(travail)})
		}
		for _, id := range []string{"20260101-100000", "20260102-100000"} {
			if err := a.RevenirSauvegarde(mac, id, nil); err != nil {
				t.Fatal(err)
			}
		}
		if err := a.AnnulerRetour(mac); err != nil {
			t.Fatal(err)
		}
		if got, err := a.ArbreTravail(mac); err != nil || got != travail {
			t.Errorf("travail = %q (%v), attendu %q", got, err, travail)
		}
		if cleErreur(a.AnnulerRetour(mac)) != "err_retour_absente" {
			t.Error("annulation possible deux fois")
		}
	}
}

// Dossier a recreer : image de la boite gardee sur le PC, sinon fournie par l'IHM.
func TestRevenirSauvegardeImages(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:7d:01")
	sansMedias(t)
	rouge := jpegUni(t, color.RGBA{200, 0, 0, 255})
	poser(t, map[string][]byte{
		ficArbre(mac):                enJSON(t, []*playlist.Node{dossier(pCat, "Cat", noeud(pH1, "H1")), favoris()}),
		cheminAffichage(mac, pPerso): rouge,
		dirBackups(mac) + "/20260101-100000.json": enJSON(t, []*playlist.Node{
			dossier(pCat, "Cat", noeud(pH1, "H1")), dossier(pPerso, "Avec image"), dossier(pCat2, "Sans image")}),
	})
	a := NewApp()
	ap, err := a.ApercevoirRetour(mac, "20260101-100000")
	if err != nil || len(ap.SansImage) != 1 || ap.SansImage[0].UUID != pCat2 || ap.DossiersAjoutes != 2 {
		t.Fatalf("apercu = %+v (%v)", ap, err)
	}
	generee := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(rouge)
	if err := a.RevenirSauvegarde(mac, "20260101-100000", map[string]string{pCat2: generee}); err != nil {
		t.Fatal(err)
	}
	d, _ := lireTravail(mac)
	p, err := preparerArbre([]*playlist.Node{dossier(pCat, "Cat", noeud(pH1, "H1")), favoris()}, d)
	if err != nil || len(p.images) != 2 {
		t.Errorf("%d image(s) a envoyer, attendu 2 (%v)", len(p.images), err)
	}
}

// Un identifiant venu de l'IHM ne designe que des sauvegardes.
func TestRevenirSauvegardeRefus(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:7e:01")
	poser(t, map[string][]byte{ficArbre(mac): enJSON(t, arbreReel()), dirBackups(mac) + "/20260101-100000.json": []byte("\x00\x00")})
	a := NewApp()
	for id, cle := range map[string]string{"../arbre": "err_retour_absente", "20250101-000000": "err_retour_absente", "20260101-100000": "err_retour_illisible"} {
		if err := a.RevenirSauvegarde(mac, id, nil); cleErreur(err) != cle {
			t.Errorf("%s : %v, attendu %s", id, err, cle)
		}
	}
	a.ecriture.Store(true)
	if err := a.RevenirSauvegarde(mac, "20260101-100000", nil); cleErreur(err) != "err_occupee" {
		t.Errorf("pendant une synchronisation : %v", err)
	}
	if l, err := a.ListerSauvegardes(mac); err != nil || len(l) != 0 {
		t.Errorf("sauvegarde abimee proposee : %v (%v)", l, err)
	}
}

// Une synchronisation qui echoue ne laisse que l'etat reel, une seule fois.
func TestSauvegardesSansRepetition(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:7f:01")
	b := preparerPublication(t, mac)
	b.refusUpload["pl_enc.bin"] = true
	for range 3 {
		if err := NewApp().publierEditions(b.connecter(), mac); cleErreur(err) != "err_envoi_echoue" {
			t.Fatalf("echec attendu, obtenu %v", err)
		}
	}
	ids := idsSauvegardes(mac)
	if len(ids) != 1 {
		t.Fatalf("sauvegardes = %v, attendu une seule", ids)
	}
	if arbre, err := lireSauvegarde(mac, ids[0]); err != nil || !playlist.Feuilles(arbre)[pH2] {
		t.Errorf("la sauvegarde n'est pas l'etat de la boite (%v)", err)
	}
	for i := range nbSauvegardes + 3 {
		if err := noterEtatBoite(mac, []*playlist.Node{dossier(pCat, fmt.Sprint("Cat ", i))}); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(idsSauvegardes(mac)); n != nbSauvegardes {
		t.Errorf("%d sauvegardes gardees, attendu %d", n, nbSauvegardes)
	}
}
