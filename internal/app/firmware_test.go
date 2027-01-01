package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/louis49/merlinus/internal/device"
	"github.com/louis49/merlinus/internal/playlist"
	"github.com/louis49/merlinus/internal/store"
)

// Controle du firmware a l'association : bloquant sous 2.1.23 ou si op5 est
// illisible, accepte a partir de 2.1.23 (y compris plus recent, non teste).
func TestControlerFirmware(t *testing.T) {
	cas := []struct {
		nom     string
		reponse []byte
		version string
		cle     string // "" = accepte
	}{
		{"valide", []byte{2, 1, 23, 0}, "2.1.23", ""},
		{"plus recent", []byte{2, 1, 24, 0}, "2.1.24", ""},
		{"majeure suivante", []byte{3, 0, 0, 0}, "3.0.0", ""},
		{"issue 2", []byte{2, 1, 16, 0}, "2.1.16", "err_firmware_ancien"},
		{"mineure anterieure", []byte{2, 0, 99, 0}, "2.0.99", "err_firmware_ancien"},
		{"reponse courte", []byte{2, 1}, "", "err_firmware_illisible"},
	}
	for _, tc := range cas {
		t.Run(tc.nom, func(t *testing.T) {
			b := nouvelleFausseBoite(t)
			b.firmware = tc.reponse
			v, err := controlerFirmware(b.connecter())
			if got := cleErreur(err); got != tc.cle {
				t.Fatalf("erreur = %v, cle attendue %q", err, tc.cle)
			}
			if tc.version != "" && v.String() != tc.version {
				t.Errorf("version = %s, attendu %s", v, tc.version)
			}
		})
	}
}

// servirBoite fait repondre b a l'adresse ou l'application cherche la boite.
func servirBoite(t *testing.T, b *fausseBoite) {
	t.Helper()
	avant := adresseBoite
	adresseBoite = b.ecouter()
	t.Cleanup(func() { adresseBoite = avant })
}

// boiteConnue inscrit la boite au registre, avec sa liste deja lue.
func boiteConnue(t *testing.T, mac string) *fausseBoite {
	t.Helper()
	b := preparerPublication(t, mac)
	if err := NewApp().majMeta(BoiteMeta{MAC: mac, Firmware: "2.1.23"}); err != nil {
		t.Fatal(err)
	}
	return b
}

// Boite mise a jour par l'editeur : aucune ecriture, d'aucune sorte, tant que
// l'utilisateur n'a pas accepte cette version precise.
func TestVersionChangeeBloqueLesEcritures(t *testing.T) {
	mac := boiteVierge(t, macTestTexte)
	b := boiteConnue(t, mac)
	servirBoite(t, b)
	a := NewApp()
	if err := store.Save(dirSauvegarde(mac)+"/pl.bin", []byte("x")); err != nil {
		t.Fatal(err)
	}
	ecritures := map[string]func() error{
		"publication":  func() error { return a.PublierEditions(mac) },
		"retablir":     func() error { return a.RetablirAjouts(mac) },
		"wifi":         func() error { return a.DefinirWifi(mac, "maison", "motdepasse") },
		"horaires":     func() error { return a.DefinirHoraires(mac, device.Horaires{}) },
		"restauration": func() error { return a.RestaurerBoite(mac) },
	}
	refusees := func(version string) {
		t.Helper()
		for nom, f := range ecritures {
			if err := f(); cleErreur(err) != "err_firmware_nouveau" || !strings.Contains(err.Error(), version) {
				t.Errorf("%s en %s : %v", nom, version, err)
			}
		}
		if fait, err := a.RegleHeure(mac); !fait || err != nil {
			t.Errorf("RegleHeure = %v, %v", fait, err)
		}
		if e := append(b.operations("upload"), b.operations("suppr")...); len(e) != 0 {
			t.Fatalf("ecritures en %s : %q", version, e)
		}
	}

	b.firmware = []byte{2, 1, 24, 0}
	refusees("2.1.24")

	if err := a.AccepterFirmware(mac, "2.1.24"); err != nil {
		t.Fatal(err)
	}
	if err := a.PublierEditions(mac); err != nil {
		t.Fatal(err)
	}
	if len(b.operations("upload pl_enc.bin")) != 1 {
		t.Error("liste non publiee apres accord")
	}
	if fait, _ := a.RegleHeure(mac); !fait || len(b.operations("upload set_time.cmd")) != 1 {
		t.Error("heure non reglee apres accord")
	}

	b.mu.Lock()
	b.journal, b.firmware = nil, []byte{2, 2, 0, 0}
	b.mu.Unlock()
	refusees("2.2.0") // l'accord ne valait que pour la 2.1.24
}

func TestControlerEcriture(t *testing.T) {
	for i, tc := range []struct {
		nom     string
		version []byte
		abimer  func(b *fausseBoite)
		cle     string
	}{
		{"version validee", []byte{2, 1, 23, 0}, nil, ""},
		// La version validee ne declenche pas de lecture supplementaire.
		{"version validee, liste non relue", []byte{2, 1, 23, 0}, func(b *fausseBoite) { b.fichiers["pl_enc.bin"] = []byte("?") }, ""},
		{"plus recente", []byte{2, 1, 24, 0}, nil, "err_firmware_nouveau"},
		{"trop ancienne", []byte{2, 1, 16, 0}, nil, "err_firmware_ancien"},
		{"version illisible", []byte{2}, nil, "err_firmware_illisible_ecriture"},
		{"liste indechiffrable", []byte{2, 1, 24, 0}, func(b *fausseBoite) { b.fichiers["pl_enc.bin"] = make([]byte, 200) }, "err_firmware_liste"},
		{"liste absente", []byte{2, 1, 24, 0}, func(b *fausseBoite) { delete(b.fichiers, "pl_enc.bin") }, "err_firmware_liste"},
		{"coupure", []byte{2, 1, 24, 0}, func(b *fausseBoite) { b.coupeGet["pl_enc.bin"] = true }, "err_lecture_playlist"},
	} {
		t.Run(tc.nom, func(t *testing.T) {
			mac := boiteVierge(t, fmt.Sprintf("02:00:00:00:71:%02d", i))
			b := boiteConnue(t, mac)
			b.firmware = tc.version
			if tc.abimer != nil {
				tc.abimer(b)
			}
			if err := NewApp().controlerEcriture(b.connecter(), mac); cleErreur(err) != tc.cle {
				t.Errorf("erreur = %v, cle attendue %q", err, tc.cle)
			}
		})
	}
}

func TestListeCoherente(t *testing.T) {
	arbre := []*playlist.Node{{UUID: pCat, Title: "Cat", Children: []*playlist.Node{{UUID: pH1, Title: "H1"}, {UUID: pH2, Title: "H2"}}}}
	for nom, tc := range map[string]struct {
		changer func(l []playlist.Item) []playlist.Item
		connus  map[string]bool
		ok      bool
	}{
		"saine":              {nil, map[string]bool{pH1: true}, true},
		"jamais lue":         {nil, nil, true},
		"vide":               {func(l []playlist.Item) []playlist.Item { return nil }, nil, false},
		"parent inexistant":  {func(l []playlist.Item) []playlist.Item { l[2].ParentID = 999; return l }, nil, false},
		"identifiant nul":    {func(l []playlist.Item) []playlist.Item { l[2].FileName = playlist.UUIDRacine; return l }, nil, false},
		"sans histoire":      {func(l []playlist.Item) []playlist.Item { return l[:2] }, nil, false},
		"rien de deja connu": {nil, map[string]bool{"b0000000-0000-4000-8000-000000000001": true}, false},
	} {
		l := playlist.SerialiserArbreV2(arbre, nil)
		if tc.changer != nil {
			l = tc.changer(l)
		}
		if err := listeCoherente(l, tc.connus); (err == nil) != tc.ok {
			t.Errorf("%s : %v", nom, err)
		}
	}
}

// Mise a jour installee pendant une coupure : la reprise n'ecrit plus rien.
func TestVersionChangeePendantCoupure(t *testing.T) {
	attentesCourtes(t, 5*time.Second)
	mac := boiteVierge(t, "02:00:00:00:72:01")
	b, ajouts := preparerGrosEnvoi(t, mac, 4)
	b.coupePendant = func(nom string) bool {
		if nom != ajouts[2]+".mp3" {
			return false
		}
		b.firmware, b.journal = []byte{2, 1, 24, 0}, nil
		return true
	}
	err := NewApp().publierEditions(b.connecterDurable(), mac)
	if cleErreur(err) != "err_firmware_nouveau" {
		t.Fatalf("erreur = %v", err)
	}
	if e := b.operations("upload"); len(e) != 0 {
		t.Errorf("ecritures apres la mise a jour : %q", e)
	}
}
