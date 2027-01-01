package app

import (
	"strings"
	"testing"

	"github.com/louis49/merlinus/internal/store"
)

// preparerDossiers importe n histoires et renvoie leurs uuids.
func preparerDossiers(t *testing.T, n int) (*App, []string) {
	t.Helper()
	viderPerso(t)
	if err := store.Remove(ficDossiersPerso); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { viderPerso(t); _ = store.Remove(ficDossiersPerso) })
	a := &App{}
	var chemins []string
	for i := range n {
		chemins = append(chemins, mp3Test(t, "h.mp3", byte(i+1)))
	}
	r, err := a.importerFichiers(chemins, "")
	if err != nil || len(r.UUIDs) != n {
		t.Fatalf("import : %+v %v", r, err)
	}
	return a, r.UUIDs
}

func creerDossier(t *testing.T, a *App, nom, parent string) string {
	t.Helper()
	id, err := a.CreerDossierPerso(nom, parent)
	if err != nil || id == "" {
		t.Fatalf("creation de %q : %q %v", nom, id, err)
	}
	return id
}

// dossiersDe : dossier de chaque histoire, tel que vu par l'interface.
func dossiersDe(t *testing.T, a *App) map[string]string {
	t.Helper()
	l, err := a.ListerHistoiresPerso()
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]string{}
	for _, h := range l {
		m[h.UUID] = h.Dossier
	}
	return m
}

func attendreErreur(t *testing.T, err error, cle string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), cle) {
		t.Errorf("erreur = %v, attendu %s", err, cle)
	}
}

func TestRangerPlusieursHistoires(t *testing.T) {
	a, u := preparerDossiers(t, 3)
	contes := creerDossier(t, a, "  Contes ", "")
	grimm := creerDossier(t, a, "Grimm", contes)
	if err := a.RangerHistoiresPerso(u[:2], grimm); err != nil {
		t.Fatal(err)
	}
	m := dossiersDe(t, a)
	if m[u[0]] != grimm || m[u[1]] != grimm || m[u[2]] != "" {
		t.Errorf("rangement : %v", m)
	}
	// Un nouvel import du meme fichier garde le rangement.
	if r, err := a.importerFichiers([]string{mp3Test(t, "h.mp3", 1)}, ""); err != nil || r.UUIDs[0] != u[0] {
		t.Fatalf("re-import : %+v %v", r, err)
	}
	if m := dossiersDe(t, a); m[u[0]] != grimm {
		t.Errorf("rangement perdu au re-import : %v", m)
	}
	if err := a.RangerHistoiresPerso(u[:1], ""); err != nil {
		t.Fatal(err)
	}
	if m := dossiersDe(t, a); m[u[0]] != "" || m[u[1]] != grimm {
		t.Errorf("retour a ranger : %v", m)
	}
	attendreErreur(t, a.RangerHistoiresPerso(u, "inconnu"), "err_dossier_absent")
	attendreErreur(t, a.RangerHistoiresPerso([]string{"../x"}, contes), "err_identifiant_invalide")
	if l, err := a.ListerDossiersPerso(); err != nil || len(l) != 2 || l[0].Nom != "Contes" || l[1].Parent != contes {
		t.Errorf("dossiers : %+v %v", l, err)
	}
}

func TestDossiersRefus(t *testing.T) {
	a, _ := preparerDossiers(t, 0)
	contes := creerDossier(t, a, "Contes", "")
	grimm := creerDossier(t, a, "Grimm", contes)
	creerDossier(t, a, "Contes", contes) // meme nom, autre niveau : permis
	_, err := a.CreerDossierPerso("Trop profond", grimm)
	attendreErreur(t, err, "err_dossier_niveau")
	_, err = a.CreerDossierPerso("contes", "")
	attendreErreur(t, err, "err_dossier_existe")
	_, err = a.CreerDossierPerso("  ", "")
	attendreErreur(t, err, "err_dossier_nom_vide")
	_, err = a.CreerDossierPerso(strings.Repeat("é", maxNomDossier+1), "")
	attendreErreur(t, err, "err_dossier_nom_long")
	_, err = a.CreerDossierPerso("X", "inconnu")
	attendreErreur(t, err, "err_dossier_absent")
	attendreErreur(t, a.RenommerDossierPerso("inconnu", "X"), "err_dossier_absent")
	if err := a.RenommerDossierPerso(contes, "CONTES"); err != nil { // changer la casse de son propre nom
		t.Error(err)
	}
	if l, _ := a.ListerDossiersPerso(); len(l) != 3 || l[0].Nom != "CONTES" {
		t.Errorf("dossiers : %+v", l)
	}
}

// Supprimer un dossier ne supprime jamais une histoire.
func TestSupprimerDossierGardeLesHistoires(t *testing.T) {
	a, u := preparerDossiers(t, 2)
	contes := creerDossier(t, a, "Contes", "")
	grimm := creerDossier(t, a, "Grimm", contes)
	andersen := creerDossier(t, a, "Andersen", contes)
	_ = a.RangerHistoiresPerso(u[:1], grimm)
	_ = a.RangerHistoiresPerso(u[1:], andersen)
	if err := a.SupprimerDossierPerso(grimm); err != nil {
		t.Fatal(err)
	}
	if m := dossiersDe(t, a); len(m) != 2 || m[u[0]] != contes || m[u[1]] != andersen {
		t.Errorf("sous-dossier supprime : %v", m)
	}
	if err := a.SupprimerDossierPerso(contes); err != nil {
		t.Fatal(err)
	}
	if m := dossiersDe(t, a); len(m) != 2 || m[u[0]] != "" || m[u[1]] != "" {
		t.Errorf("dossier supprime : %v", m)
	}
	if l, _ := a.ListerDossiersPerso(); len(l) != 0 {
		t.Errorf("dossiers restants : %+v", l)
	}
}

func TestSupprimerHistoireRetireSonRangement(t *testing.T) {
	a, u := preparerDossiers(t, 1)
	_ = a.RangerHistoiresPerso(u, creerDossier(t, a, "Contes", ""))
	if err := a.SupprimerHistoirePerso(u[0]); err != nil {
		t.Fatal(err)
	}
	if r, err := lireDossiers(); err != nil || len(r.Rangement) != 0 || len(r.Dossiers) != 1 {
		t.Errorf("registre : %+v %v", r, err)
	}
}

// Registre illisible : rien n'est ecrase, les histoires restent visibles.
func TestDossiersIllisibles(t *testing.T) {
	a, u := preparerDossiers(t, 1)
	if err := store.Save(ficDossiersPerso, []byte("{abime")); err != nil {
		t.Fatal(err)
	}
	_, err := a.ListerDossiersPerso()
	attendreErreur(t, err, "err_dossier_illisible")
	_, err = a.CreerDossierPerso("Contes", "")
	attendreErreur(t, err, "err_dossier_illisible")
	attendreErreur(t, a.RangerHistoiresPerso(u, ""), "err_dossier_illisible")
	if m := dossiersDe(t, a); len(m) != 1 {
		t.Errorf("histoires : %v", m)
	}
	if d, err := store.Load(ficDossiersPerso); err != nil || string(d) != "{abime" {
		t.Errorf("registre reecrit : %q %v", d, err)
	}
}

// Un import range chaque nouvelle histoire dans le dossier demande ; celle qui
// est deja rangee ailleurs ne bouge pas.
func TestImportRangeDansLeDossier(t *testing.T) {
	a, u := preparerDossiers(t, 1)
	contes, musique := creerDossier(t, a, "Contes", ""), creerDossier(t, a, "Musique", "")
	if err := a.RangerHistoiresPerso(u, musique); err != nil {
		t.Fatal(err)
	}
	r, err := a.importerFichiers([]string{mp3Test(t, "h.mp3", 1), mp3Test(t, "h.mp3", 2)}, contes)
	if err != nil || r.Importes != 2 || len(r.Echecs) != 0 {
		t.Fatalf("import : %+v %v", r, err)
	}
	if m := dossiersDe(t, a); m[u[0]] != musique || m[r.UUIDs[1]] != contes {
		t.Errorf("rangement : %v", m)
	}
	// Dossier supprime entre-temps : l'histoire reste a ranger, sans echec.
	r, err = a.importerFichiers([]string{mp3Test(t, "h.mp3", 3)}, "inconnu")
	if err != nil || r.Importes != 1 || len(r.Echecs) != 0 {
		t.Fatalf("import : %+v %v", r, err)
	}
	if m := dossiersDe(t, a); m[r.UUIDs[0]] != "" {
		t.Errorf("rangement inattendu : %v", m)
	}
}
