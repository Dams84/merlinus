package app

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"

	"github.com/louis49/merlinus/internal/library"
	"github.com/louis49/merlinus/internal/store"
)

// flacTest ecrit un FLAC mono d'une seconde environ ; graine distingue les
// contenus.
func flacTest(t *testing.T, nom string, graine int32) string {
	t.Helper()
	c := filepath.Join(t.TempDir(), nom)
	f, err := os.Create(c)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	const blocs, taille = 11, 4096
	enc, err := flac.NewEncoder(f, &meta.StreamInfo{BlockSizeMin: taille, BlockSizeMax: taille, SampleRate: 44100, NChannels: 1, BitsPerSample: 16, NSamples: blocs * taille})
	if err != nil {
		t.Fatal(err)
	}
	s := make([]int32, taille)
	for i := range s {
		s[i] = (int32(i)*37+graine)%8000 - 4000
	}
	for range blocs {
		tr := &frame.Frame{
			Header:    frame.Header{BlockSize: taille, SampleRate: 44100, Channels: frame.ChannelsMono, BitsPerSample: 16},
			Subframes: []*frame.Subframe{{SubHeader: frame.SubHeader{Pred: frame.PredVerbatim}, Samples: slices.Clone(s), NSamples: taille}},
		}
		if err := enc.WriteFrame(tr); err != nil {
			t.Fatal(err)
		}
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	return c
}

// Un lot melange : un FLAC illisible est signale, les autres passent.
func TestImporterFLACDansUnLot(t *testing.T) {
	viderPerso(t)
	casse := filepath.Join(t.TempDir(), "casse.flac")
	if err := os.WriteFile(casse, bytes.Repeat([]byte("fLaC"), 500), 0o600); err != nil {
		t.Fatal(err)
	}
	a := &App{}
	r, err := a.ImporterFichiersDeposes([]string{flacTest(t, "Berceuse.FLAC", 1), casse, mp3Test(t, "b.mp3", 2)}, "")
	if err != nil || r.Importes != 2 || len(r.Echecs) != 1 || r.Arrete {
		t.Fatalf("resultat %+v, err %v", r, err)
	}
	if e := r.Echecs[0]; e.Nom != "casse.flac" || !strings.Contains(e.Erreur, "err_perso_fichier") {
		t.Errorf("echec : %+v", e)
	}
	l, err := a.ListerHistoiresPerso()
	if err != nil || len(l) != 2 || l[0].Titre != "Berceuse" || l[0].Ext != "mp3" || l[0].Duree != 1 {
		t.Errorf("registre : %+v, %v", l, err)
	}
	viderPerso(t)
}

// Un FLAC n'est pas soumis au plafond de 200 Mo des fichiers lus en memoire.
func TestImporterFLACPlafond(t *testing.T) {
	gros := filepath.Join(t.TempDir(), "gros.flac")
	f, err := os.Create(gros)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(tailleMaxImport + 1); err != nil { // fichier creux
		t.Fatal(err)
	}
	f.Close()
	if _, err := (&App{}).importerChemin(gros, nil); cleErreur(err) != "err_perso_fichier" {
		t.Errorf("erreur %v, attendu : refuse pour son contenu, pas pour sa taille", err)
	}
}

// « Arreter » pendant une conversion : ce fichier et les suivants ne sont pas
// importes, et un nouvel import repart normalement.
func TestArreterImport(t *testing.T) {
	viderPerso(t)
	a := &App{}
	c := flacTest(t, "a.flac", 1)
	_, err := a.importerChemin(c, func(int) bool { a.ArreterImport(); return !a.arretImport.Load() })
	if err != library.ErrArret {
		t.Fatalf("erreur %v", err)
	}
	if l, _ := a.lirePerso(); len(l) != 0 || len(store.ListerDir(library.DirBibliotheque)) != 0 {
		t.Errorf("reste : %+v, %v", l, store.ListerDir(library.DirBibliotheque))
	}
	if r, err := a.importerFichiers([]string{c}, ""); err != nil || r.Importes != 1 || r.Arrete {
		t.Errorf("nouvel import : %+v, %v", r, err)
	}
	viderPerso(t)
}

// Une conversion coupee par la fermeture laisse un temporaire : le menage
// l'efface, sans toucher a une ecriture en cours.
func TestMenageTemporaires(t *testing.T) {
	viderPerso(t)
	vieux, neuf := library.DirBibliotheque+"/.x.mp3.tmp-1", library.DirBibliotheque+"/.y.mp3.tmp-2"
	for _, f := range []string{vieux, neuf} {
		if err := store.Save(f, []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	dir, _ := store.Dir()
	hier := time.Now().Add(-24 * time.Hour)
	if err := os.Chtimes(filepath.Join(dir, filepath.FromSlash(vieux)), hier, hier); err != nil {
		t.Fatal(err)
	}
	(&App{}).menageDemarrage()
	if store.Has(vieux) || !store.Has(neuf) {
		t.Errorf("reste : %v", store.ListerDir(library.DirBibliotheque))
	}
	viderPerso(t)
}

// Une histoire venue d'un FLAC part sur la boite en MP3, a l'identique de la
// bibliotheque.
func TestPublierHistoireFLAC(t *testing.T) {
	viderPerso(t)
	mac := boiteVierge(t, "02:00:00:00:5c:21")
	b := preparerPublication(t, mac)
	a := NewApp()
	u, err := a.importerChemin(flacTest(t, "Berceuse.flac", 3), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(library.CheminIllustration(u), contenu("i", 600)); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ficTravail(mac), []byte(`[{"uuid":"`+pCat+`","title":"Cat","child":[{"uuid":"`+pH1+`","title":"H1"},{"uuid":"`+pH2+`","title":"H2"},{"uuid":"`+u+`","title":"Berceuse","_new":true}]}]`)); err != nil {
		t.Fatal(err)
	}
	if err := a.publierEditions(b.connecter(), mac); err != nil {
		t.Fatal(err)
	}
	mp3, err := store.Load(library.CheminAudio(u, "mp3"))
	if err != nil || len(mp3) == 0 || !bytes.Equal(b.fichiers[u+".mp3"], mp3) {
		t.Errorf("MP3 recu : %d octets, attendu %d (%v)", len(b.fichiers[u+".mp3"]), len(mp3), err)
	}
	for n := range b.fichiers {
		if strings.HasSuffix(n, ".flac") {
			t.Errorf("FLAC envoye : %s", n)
		}
	}
}
