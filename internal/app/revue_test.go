package app

// Non-regression des defauts trouves par la revue du 2027-01-01 : chaque test
// echouait avant la correction correspondante.

import (
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/louis49/merlinus/internal/device"
	"github.com/louis49/merlinus/internal/library"
	"github.com/louis49/merlinus/internal/playlist"
	"github.com/louis49/merlinus/internal/protocol"
	"github.com/louis49/merlinus/internal/store"
)

// viderRegistre isole un test qui ecrit le registre.
func viderRegistre(t *testing.T) {
	t.Helper()
	vider := func() { _, _ = store.Remove(ficRegistre), store.Remove(ficRegistreSecours) }
	vider()
	t.Cleanup(vider)
}

// La liaison coupe juste apres l'adoption : la synchronisation suivante efface
// quand meme les medias de l'histoire retiree, sans attendre fichier par fichier.
func TestEffacementReprisApresCoupure(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:5e:01")
	b := preparerPublication(t, mac)
	b.coupeApres = "check_playlist.cmd"
	a := NewApp()
	debut := time.Now()
	if err := a.publierEditions(b.connecter(), mac); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(debut); d > 5*time.Second {
		t.Errorf("menage sur une liaison coupee : %s", d)
	}
	if _, ok := b.fichiers[pH2+".mp3"]; !ok {
		t.Fatal("la coupure simulee n'a pas empeche l'effacement : test sans objet")
	}
	if !a.EffacementsEnAttente(mac) || !a.EditionsEnAttente(mac) {
		t.Error("menage inacheve non signale : le bouton de synchronisation resterait grise")
	}
	b.coupeApres = ""
	if err := a.publierEditions(b.connecter(), mac); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".mp3", ".jpg"} {
		if _, ok := b.fichiers[pH2+ext]; ok {
			t.Errorf("%s reste sur la carte", pH2+ext)
		}
	}
	if a.EffacementsEnAttente(mac) || a.EditionsEnAttente(mac) {
		t.Error("effacements encore en attente")
	}
}

// Une histoire remise entre-temps n'est jamais effacee par un menage en retard.
func TestEffacementsAFaireEpargneLesRemises(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:5e:02")
	noterEffacements(mac, []string{pH1 + ".mp3", pH2 + ".mp3", "pl_enc.bin", "fav.bin", uuidNul + ".jpg"})
	got := effacementsAFaire(mac, nil, map[string]bool{strings.ToUpper(pH1): true})
	if !slices.Equal(got, []string{pH2 + ".mp3"}) {
		t.Errorf("effacements = %v", got)
	}
}

// L'app officielle a retire une histoire deja synchronisee et efface ses medias :
// la publication suivante la remet dans l'arbre ET renvoie ses fichiers.
func TestMediasEffacesRenvoyes(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:5e:03")
	b := preparerPublication(t, mac)
	a := NewApp()
	if err := a.publierEditions(b.connecter(), mac); err != nil {
		t.Fatal(err)
	}
	b.poserPlaylist([]*playlist.Node{{UUID: pCat, Title: "Cat", Children: []*playlist.Node{{UUID: pH1, Title: "H1"}}}, arbreReel()[1]})
	delete(b.fichiers, pH3+".mp3")
	delete(b.fichiers, pH3+".jpg")
	travail := `[{"uuid":"` + pCat + `","title":"Cat","_titre":"Renommee","child":[{"uuid":"` + pH1 + `","title":"H1"},{"uuid":"` + pH3 + `","title":"H3"}]}]`
	if err := a.EnregistrerArbreTravail(mac, travail); err != nil {
		t.Fatal(err)
	}
	if err := a.publierEditions(b.connecter(), mac); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".mp3", ".jpg"} {
		if _, ok := b.fichiers[pH3+ext]; !ok {
			t.Errorf("%s dans la playlist mais absent de la carte", pH3+ext)
		}
	}
}

// Une categorie vide creee ailleurs n'est pas perdue ; retiree expres, elle l'est.
func TestConteneurInconnuConserve(t *testing.T) {
	const neuve = "c0000000-0000-4000-8000-0000000000cc"
	reel := append(arbreReel(), &playlist.Node{UUID: neuve, Title: "Ajoutee ailleurs", Children: []*playlist.Node{}})
	base := `{"uuid":"` + pCat + `","title":"Cat","child":[{"uuid":"` + pH1 + `","title":"H1"},{"uuid":"` + pH2 + `","title":"H2"}]}`
	p, err := preparerArbre(reel, []byte(`[`+base+`]`))
	if err != nil {
		t.Fatal(err)
	}
	if !playlist.UUIDs(p.publie)[neuve] {
		t.Error("categorie ajoutee par l'app officielle supprimee sans un mot")
	}
	p, err = preparerArbre(reel, []byte(`[`+base+`,{"uuid":"`+neuve+`","title":"Ajoutee ailleurs","_rem":true,"child":[]}]`))
	if err != nil {
		t.Fatal(err)
	}
	if playlist.UUIDs(p.publie)[neuve] {
		t.Error("categorie retiree expres mais republiee")
	}
}

// Une reponse en retard n'est pas prise pour celle de la commande suivante.
func TestReponseTardiveSansDecalage(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	lente := true
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			for {
				h := make([]byte, 1)
				if _, err := io.ReadFull(conn, h); err != nil {
					break
				}
				r := make([]byte, int(h[0]))
				_, _ = io.ReadFull(conn, r)
				op, _, _ := protocol.ParseFrame(append(h, r...))
				if lente {
					lente = false
					time.Sleep(150 * time.Millisecond)
				}
				var p []byte
				if op == protocol.OpMAC {
					p = macTest
				}
				f, _ := protocol.BuildFrame(op, p)
				_, _ = conn.Write(f)
			}
			conn.Close()
		}
	}()
	c, err := device.Dial(ln.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetTimeout(100 * time.Millisecond)
	for i := 0; i < 8 && c.Ping() != nil; i++ {
	}
	c.SetTimeout(time.Second)
	if err := NewApp().verifierIdentite(c, macTestTexte); err != nil {
		t.Errorf("identite apres un ping en retard : %v", err)
	}
}

// Une sonde de fond ne fait pas refuser une action de l'utilisateur.
func TestEcriturePatienteSiOccupee(t *testing.T) {
	a := NewApp()
	a.connMu.Lock()
	time.AfterFunc(100*time.Millisecond, a.connMu.Unlock)
	if !a.prendreConnexion(3 * time.Second) {
		t.Fatal("refus alors que la connexion se libere")
	}
	if a.prendreConnexion(60 * time.Millisecond) {
		t.Error("connexion prise deux fois")
	}
}

// Registre abime : la copie de secours prend le relais ; sans elle, erreur et
// fichier intact.
func TestRegistreAbime(t *testing.T) {
	viderRegistre(t)
	a := NewApp()
	if err := a.majMeta(BoiteMeta{MAC: "02:00:00:00:5e:04", Nom: "Zoe"}); err != nil {
		t.Fatal(err)
	}
	abime := []byte(`[{"mac":`)
	if err := store.Save(ficRegistre, abime); err != nil {
		t.Fatal(err)
	}
	if l := a.lireRegistre(); len(l) != 1 || l[0].Nom != "Zoe" {
		t.Errorf("registre de secours non lu : %v", l)
	}
	if err := store.Save(ficRegistreSecours, abime); err != nil {
		t.Fatal(err)
	}
	if err := a.majMeta(BoiteMeta{MAC: "02:00:00:00:5e:05"}); err == nil {
		t.Error("association annoncee reussie alors que rien n'est enregistre")
	}
	if d, _ := store.Load(ficRegistre); string(d) != string(abime) {
		t.Errorf("registre abime ecrase : %s", d)
	}
}

// Arbre de travail abime : copie de secours, sinon erreur (jamais "rien").
func TestTravailAbime(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:5e:06")
	a := NewApp()
	if s, err := a.ArbreTravail(mac); s != "" || err != nil {
		t.Fatalf("sans edition : %q, %v", s, err)
	}
	if err := a.EnregistrerArbreTravail(mac, `[{"uuid":"x"}]`); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ficTravail(mac), make([]byte, 40)); err != nil { // zeros apres une coupure
		t.Fatal(err)
	}
	if s, err := a.ArbreTravail(mac); err != nil || s != `[{"uuid":"x"}]` {
		t.Errorf("secours : %q, %v", s, err)
	}
	if err := store.Remove(ficTravailSecours(mac)); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ArbreTravail(mac); cleErreur(err) != "err_travail_illisible" {
		t.Errorf("travail abime sans secours : %v", err)
	}
	if err := supprimerTravail(mac); err != nil {
		t.Fatal(err)
	}
}

// Vider le cache ne fait plus effacer la bibliotheque, y compris pour un arbre
// herite d'une version precedente ; une boite sans arbre suspend la purge.
func TestPurgeSansCache(t *testing.T) {
	viderRegistre(t)
	mac := boiteVierge(t, "02:00:00:00:5e:07")
	a := NewApp()
	if err := a.majMeta(BoiteMeta{MAC: mac}); err != nil {
		t.Fatal(err)
	}
	const u = "b0000000-0000-4000-8000-00000000005e"
	audio := library.CheminAudio(u, "mp3")
	if err := errors.Join(store.Save(audio, []byte("x")),
		store.Save(dirCacheBoite(mac)+"/arbre.json", []byte(`[{"uuid":"`+u+`"}]`))); err != nil {
		t.Fatal(err)
	}
	a.menageDemarrage()
	if !store.Has(ficArbre(mac)) || store.Has(dirCacheBoite(mac)+"/arbre.json") {
		t.Error("arbre non migre vers travail/")
	}
	_ = store.RemoveDir(dirCacheBoite(mac))
	if _, _, err := purgerBibliotheque(); err != nil || !store.Has(audio) {
		t.Errorf("cache vide : audio garde = %v, %v", store.Has(audio), err)
	}
	_ = store.Remove(ficArbre(mac))
	if _, _, err := purgerBibliotheque(); err == nil || !store.Has(audio) {
		t.Errorf("arbre inconnu : audio garde = %v, %v", store.Has(audio), err)
	}
	_ = store.Remove(audio)
}

// Fermer pendant une ecriture demande confirmation.
func TestFermeturePendantEcriture(t *testing.T) {
	a := NewApp()
	if a.avantFermeture(nil) {
		t.Error("fermeture refusee au repos")
	}
	a.ecriture.Store(true)
	if !a.avantFermeture(nil) {
		t.Error("fermeture acceptee pendant une synchronisation")
	}
	a.quitterQuandMeme.Store(true)
	if a.avantFermeture(nil) {
		t.Error("fermeture confirmee mais refusee")
	}
}
