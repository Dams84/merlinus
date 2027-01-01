package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/louis49/merlinus/internal/library"
	"github.com/louis49/merlinus/internal/playlist"
	"github.com/louis49/merlinus/internal/store"
)

// attentesCourtes : pas de pause de 2 s ni d'attente de 10 min dans les tests.
func attentesCourtes(t *testing.T, attente time.Duration) {
	t.Helper()
	a, p := attenteRetour, pauseRetour
	attenteRetour, pauseRetour = attente, time.Millisecond
	t.Cleanup(func() { attenteRetour, pauseRetour = a, p })
}

// preparerGrosEnvoi : n histoires ajoutees a la liste de la boite.
func preparerGrosEnvoi(t *testing.T, mac string, n int) (*fausseBoite, []string) {
	t.Helper()
	b := preparerPublication(t, mac)
	enfants := []map[string]any{{"uuid": pH1, "title": "H1"}, {"uuid": pH2, "title": "H2"}}
	var ajouts []string
	for i := range n {
		u := fmt.Sprintf("b0000000-0000-4000-8000-%012d", i)
		ajouts = append(ajouts, u)
		enfants = append(enfants, map[string]any{"uuid": u, "title": fmt.Sprintf("Ajout %d", i), "_new": true})
		for rel, d := range map[string][]byte{
			library.CheminAudio(u, "mp3"): bytes.Repeat([]byte{byte(i)}, 4000),
			library.CheminIllustration(u): bytes.Repeat([]byte{byte(i), 1}, 300),
		} {
			if err := store.Save(rel, d); err != nil {
				t.Fatal(err)
			}
		}
	}
	d, err := json.Marshal([]map[string]any{{"uuid": pCat, "title": "Cat", "child": enfants}})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ficTravail(mac), d); err != nil {
		t.Fatal(err)
	}
	return b, ajouts
}

// 200 histoires, liaison coupee plusieurs fois (en plein envoi, a la
// verification, sur la liste finale) : la synchronisation va au bout seule et
// aucun fichier recu n'est renvoye.
func TestCoupuresPendantGrosEnvoi(t *testing.T) {
	attentesCourtes(t, 10*time.Second)
	mac := boiteVierge(t, "02:00:00:00:60:01")
	b, ajouts := preparerGrosEnvoi(t, mac, 200)
	aCouper := map[string]bool{ajouts[40] + ".mp3": true, ajouts[80] + ".jpg": true, "pl_enc.bin": true}
	b.coupePendant = func(nom string) bool { c := aCouper[nom]; delete(aCouper, nom); return c }
	shaACouper := map[string]bool{ajouts[120] + ".mp3": true}
	b.coupeSha = func(nom string) bool { c := shaACouper[nom]; delete(shaACouper, nom); return c }

	if err := NewApp().publierEditions(b.connecterDurable(), mac); err != nil {
		t.Fatal(err)
	}
	if len(aCouper)+len(shaACouper) != 0 {
		t.Fatalf("coupures non jouees : %v %v", aCouper, shaACouper)
	}
	f := playlist.Feuilles(b.arbreAdopte())
	for _, u := range ajouts {
		if !f[u] || b.fichiers[u+".mp3"] == nil || b.fichiers[u+".jpg"] == nil {
			t.Errorf("%s absent de la boite", u)
		}
	}
	if n := len(b.operations("upload b0000000")); n != 400 {
		t.Errorf("%d envois recus, attendu 400", n)
	}
}

// La boite ne revient pas, ou coupe toujours sur le meme fichier : echec clair,
// liste de la boite intacte, editions gardees.
func TestCoupureSansRetour(t *testing.T) {
	for i, nom := range []string{"absente", "coupe toujours"} {
		t.Run(nom, func(t *testing.T) {
			attentesCourtes(t, 50*time.Millisecond)
			mac := boiteVierge(t, fmt.Sprintf("02:00:00:00:60:1%d", i))
			b := preparerPublication(t, mac)
			avant := b.fichiers["pl_enc.bin"]
			coupures := 0
			b.coupePendant = func(string) bool { coupures++; b.absente = i == 0; return true }
			err := NewApp().publierEditions(b.connecterDurable(), mac)
			if cleErreur(err) != "err_envoi_echoue" {
				t.Fatalf("err = %v", err)
			}
			b.mu.Lock() // la fausse boite sert encore des connexions
			defer b.mu.Unlock()
			if attendu := []int{1, maxCoupures + 1}[i]; coupures != attendu {
				t.Errorf("%d coupures, attendu %d", coupures, attendu)
			}
			if !bytes.Equal(b.fichiers["pl_enc.bin"], avant) || !store.Has(ficTravail(mac)) {
				t.Error("liste de la boite changee, ou editions perdues")
			}
		})
	}
}

// « Arreter » fonctionne pendant l'attente.
func TestArretPendantAttente(t *testing.T) {
	attentesCourtes(t, 10*time.Second)
	mac := boiteVierge(t, "02:00:00:00:60:03")
	b := preparerPublication(t, mac)
	a := NewApp()
	b.coupePendant = func(string) bool { b.absente = true; a.ArreterSynchro(); return true }
	if err := a.publierEditions(b.connecterDurable(), mac); cleErreur(err) != "err_sync_arretee" {
		t.Fatalf("err = %v", err)
	}
}

// Au retour, une autre boite ou une liste changee par une autre application :
// rien n'est plus ecrit.
func TestRetourInattendu(t *testing.T) {
	for i, tc := range []struct {
		nom, cle string
		effet    func(b *fausseBoite)
	}{
		{"autre boite", "err_autre_boite_anonyme", func(b *fausseBoite) { b.mac = []byte{2, 9, 9, 9, 9, 9} }},
		{"liste changee", "err_envoi_echoue", func(b *fausseBoite) { b.poserPlaylist(arbreReel()[:1]) }},
	} {
		t.Run(tc.nom, func(t *testing.T) {
			attentesCourtes(t, 10*time.Second)
			mac := boiteVierge(t, fmt.Sprintf("02:00:00:00:60:2%d", i))
			b := preparerPublication(t, mac)
			c := b.connecterDurable()
			if _, err := c.MAC(); err != nil { // fait par connecterPourEcrire
				t.Fatal(err)
			}
			b.coupePendant = func(string) bool { tc.effet(b); return true }
			if err := NewApp().publierEditions(c, mac); cleErreur(err) != tc.cle {
				t.Fatalf("err = %v", err)
			}
			if env := b.operations("upload "); len(env) != 0 {
				t.Errorf("envois apres le retour : %s", strings.Join(env, ", "))
			}
		})
	}
}

// Merlinus relance apres une coupure : ce qui manque part avant la verification
// de ce qui est deja arrive, pour que chaque lancement avance.
func TestRelanceEnvoieDAbordCeQuiManque(t *testing.T) {
	attentesCourtes(t, 20*time.Millisecond)
	mac := boiteVierge(t, "02:00:00:00:60:04")
	b, ajouts := preparerGrosEnvoi(t, mac, 20)
	b.coupePendant = func(nom string) bool { b.absente = nom == ajouts[10]+".mp3"; return b.absente }
	if err := NewApp().publierEditions(b.connecterDurable(), mac); cleErreur(err) != "err_envoi_echoue" {
		t.Fatalf("err = %v", err)
	}
	b.mu.Lock()
	b.coupePendant, b.absente = nil, false
	recus, verifiesAvant := len(b.fichiers), 0
	b.coupeSha = func(nom string) bool { // ne coupe pas : observe l'ordre
		if _, la := b.fichiers[nom]; la && strings.HasPrefix(nom, "b0") && len(b.fichiers) < recus+20 {
			verifiesAvant++
		}
		return false
	}
	b.mu.Unlock()
	if err := NewApp().publierEditions(b.connecterDurable(), mac); err != nil {
		t.Fatal(err)
	}
	if verifiesAvant != 0 {
		t.Errorf("%d fichiers deja recus verifies avant la fin des envois", verifiesAvant)
	}
	if n := len(b.operations("upload b0000000")); n != 40 {
		t.Errorf("%d envois, attendu 40", n)
	}
	if f := playlist.Feuilles(b.arbreAdopte()); !f[ajouts[0]] || !f[ajouts[19]] {
		t.Error("liste incomplete")
	}
}

// Un gros envoi donne des signes de vie reguliers a la boite.
func TestSigneDeViePendantEnvoi(t *testing.T) {
	defaut := intervalleSigne
	intervalleSigne = 0
	t.Cleanup(func() { intervalleSigne = defaut })
	mac := boiteVierge(t, "02:00:00:00:60:05")
	b, _ := preparerGrosEnvoi(t, mac, 5)
	if err := NewApp().publierEditions(b.connecter(), mac); err != nil {
		t.Fatal(err)
	}
	if b.pings < 10 {
		t.Errorf("%d signes de vie pour 11 fichiers", b.pings)
	}
}
