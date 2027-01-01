package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/louis49/merlinus/internal/device"
	"github.com/louis49/merlinus/internal/library"
	"github.com/louis49/merlinus/internal/playlist"
	"github.com/louis49/merlinus/internal/store"
)

// Apres un gros envoi, changer peu de chose ne fait pas relire toute la boite.
func TestPasDeRelectureApresPublication(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:62:01")
	b, ajouts := preparerGrosEnvoi(t, mac, 200)
	if err := NewApp().publierEditions(b.connecter(), mac); err != nil {
		t.Fatal(err)
	}
	if !mediasConfirmes(mac, clairDe(t, b)) {
		t.Error("liste publiee non notee comme confirmee")
	}
	b.op31, b.relus = 0, 0
	// Aucune edition : la meme liste repart.
	if err := NewApp().publierEditions(b.connecter(), mac); err != nil {
		t.Fatal(err)
	}
	if b.relus != 0 {
		t.Errorf("%d fichiers demandes, %d relus par la boite", b.op31, b.relus)
	}

	// Une autre application change la liste et efface un fichier : il revient, et
	// seule la presence est demandee.
	perdu := ajouts[7] + ".mp3"
	arbre := b.arbreAdopte()
	arbre[0].Children = slices.DeleteFunc(arbre[0].Children, func(n *playlist.Node) bool { return n.UUID == pH2 })
	b.poserPlaylist(arbre)
	delete(b.fichiers, perdu)
	b.op31, b.relus = 0, 0
	if err := NewApp().publierEditions(b.connecter(), mac); err != nil {
		t.Fatal(err)
	}
	if b.fichiers[perdu] == nil {
		t.Error("fichier efface par une autre application non renvoye")
	}
	if b.op31 < 400 || b.relus > 1 { // le fichier renvoye passe par la reprise
		t.Errorf("%d fichiers demandes, %d relus", b.op31, b.relus)
	}
}

func clairDe(t *testing.T, b *fausseBoite) []byte {
	t.Helper()
	clair, err := device.DechiffrerPlaylist(b.mac, b.fichiers["pl_enc.bin"])
	if err != nil {
		t.Fatal(err)
	}
	return clair
}

// Une verification trop longue n'empeche pas l'envoi, et sera refaite.
func TestVerificationLimitee(t *testing.T) {
	defaut := dureeMaxVerification
	dureeMaxVerification = 0
	t.Cleanup(func() { dureeMaxVerification = defaut })
	mac := boiteVierge(t, "02:00:00:00:62:02")
	b := preparerPublication(t, mac)
	if err := store.Save(library.CheminAudio(pH1, "mp3"), contenu("m", 3000)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Remove(library.CheminAudio(pH1, "mp3")) })
	if err := NewApp().publierEditions(b.connecter(), mac); err != nil {
		t.Fatal(err)
	}
	if len(b.operations("get check_playlist.cmd")) != 1 || store.Has(ficMediasConfirmes(mac)) {
		t.Error("liste non adoptee, ou medias notes comme confirmes a tort")
	}
	if !strings.Contains(strings.Join(b.operations("upload "), " "), pH3+".mp3") {
		t.Error("ajout non envoye")
	}
}
