package app

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/louis49/merlinus/internal/library"
	"github.com/louis49/merlinus/internal/store"
)

func viderPerso(t *testing.T) {
	t.Helper()
	for _, d := range []string{library.DirBibliotheque, "travail/boites", "cache/boites"} {
		if err := store.RemoveDir(d); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{ficPerso, ficPersoSecours, ficImport, ficImage} {
		if err := store.Remove(f); err != nil {
			t.Fatal(err)
		}
	}
}

func mp3Test(t *testing.T, nom string, graine byte) string {
	t.Helper()
	c := filepath.Join(t.TempDir(), nom)
	if err := os.WriteFile(c, append([]byte{0xFF, 0xFB, 0x90}, bytes.Repeat([]byte{graine}, 2000)...), 0o600); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestImporterFichiersContinueApresEchec(t *testing.T) {
	viderPerso(t)
	gros := filepath.Join(t.TempDir(), "gros.mp3")
	f, err := os.Create(gros)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(tailleMaxImport + 1); err != nil { // fichier creux
		t.Fatal(err)
	}
	f.Close()
	a := &App{}
	r, err := a.ImporterFichiersDeposes([]string{mp3Test(t, "a.mp3", 1), gros, filepath.Join(t.TempDir(), "photo.png"), mp3Test(t, "b.mp3", 2)}, "")
	if err != nil || r.Importes != 2 || len(r.Echecs) != 2 {
		t.Fatalf("resultat %+v, err %v", r, err)
	}
	if !strings.Contains(r.Echecs[0].Erreur, "err_perso_trop_gros") || !strings.Contains(r.Echecs[1].Erreur, "err_perso_format") {
		t.Errorf("raisons : %+v", r.Echecs)
	}
	if l, err := a.ListerHistoiresPerso(); err != nil || len(l) != 2 {
		t.Errorf("registre : %d histoires, err %v", len(l), err)
	}
}

// Registre illisible (ex. rempli de zeros apres une coupure) : la copie de
// secours prend le relais ; sans elle, import refuse et AUCUN audio efface.
func TestPersoIllisibleNePerdRien(t *testing.T) {
	viderPerso(t)
	a := &App{}
	if r, err := a.importerFichiers([]string{mp3Test(t, "a.mp3", 1), mp3Test(t, "b.mp3", 2)}, ""); err != nil || r.Importes != 2 {
		t.Fatalf("preparation : %+v %v", r, err)
	}
	if err := store.Save(ficPerso, make([]byte, 300)); err != nil {
		t.Fatal(err)
	}
	a.menageDemarrage()
	if n := len(store.ListerDir(library.DirBibliotheque)); n != 2 {
		t.Fatalf("menage : %d audios restants, attendu 2", n)
	}
	if l, err := a.ListerHistoiresPerso(); err != nil || len(l) != 2 {
		t.Fatalf("copie de secours : %d histoires, err %v", len(l), err)
	}

	if err := store.Save(ficPersoSecours, []byte("{")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.importerFichiers([]string{mp3Test(t, "c.mp3", 3)}, ""); err == nil {
		t.Error("import accepte sur un registre illisible")
	}
	a.menageDemarrage()
	if n := len(store.ListerDir(library.DirBibliotheque)); n != 2 {
		t.Errorf("menage sans copie : %d audios restants, attendu 2", n)
	}
	if d, _ := store.Load(ficPerso); len(d) != 300 {
		t.Errorf("registre illisible reecrit (%d octets)", len(d))
	}
	viderPerso(t)
}

func TestAssurerSecoursPerso(t *testing.T) {
	viderPerso(t)
	if err := store.Save(ficPerso, []byte(`[{"uuid":"u","titre":"T"}]`)); err != nil {
		t.Fatal(err)
	}
	(&App{}).assurerSecoursPerso()
	if l, ok, err := decoderPerso(ficPersoSecours); !ok || err != nil || len(l) != 1 {
		t.Errorf("copie : %v %v %v", l, ok, err)
	}
	viderPerso(t)
}

func TestPremierDossierIgnoreMuet(t *testing.T) {
	existe := func(c string) bool {
		if c == "reseau" {
			time.Sleep(time.Second)
		}
		return c != "absent"
	}
	debut := time.Now()
	if got := premierDossier([]string{"", "absent", "reseau", "local"}, existe, 20*time.Millisecond); got != "local" {
		t.Errorf("dossier = %q", got)
	}
	if d := time.Since(debut); d > 500*time.Millisecond {
		t.Errorf("attente %v", d)
	}
}

// Sans console, stderr est invalide : le journal doit quand meme s'ecrire.
func TestBrancherJournalSansConsole(t *testing.T) {
	stdout, stderr := os.Stdout, os.Stderr
	defer func() { os.Stdout, os.Stderr = stdout, stderr; log.SetOutput(stderr) }()
	ferme, err := os.Create(filepath.Join(t.TempDir(), "x"))
	if err != nil {
		t.Fatal(err)
	}
	ferme.Close()
	f, err := os.Create(filepath.Join(t.TempDir(), "merlinus.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	os.Stdout, os.Stderr = ferme, ferme
	brancherJournal(f)
	log.Print("essai")
	journalWails{}.Error(`process message error: C{"args":["ssid","motdepasse"]} -> panique`)
	b, _ := os.ReadFile(f.Name())
	if !strings.Contains(string(b), "essai") || !strings.Contains(string(b), "panique") || os.Stdout != f {
		t.Errorf("journal = %q", b)
	}
	if strings.Contains(string(b), "motdepasse") {
		t.Error("arguments de l'appel ecrits dans le journal")
	}
}
