package app

import (
	"crypto/sha256"
	"encoding/hex"
	"log"
	"time"

	"github.com/louis49/merlinus/internal/store"
)

// Medias confirmes : empreinte de la liste (en clair) de la derniere publication
// dont tous les medias ont ete vus sur la boite. Seule une autre publication
// (app officielle) peut en effacer, et elle change la liste : tant que la boite
// porte la meme, un controle bref suffit. Sans cela, chaque synchronisation
// interrogerait longuement la boite pour des centaines de fichiers.

// Au-dela de ces durees, on publie sans tout verifier : la boite quitte le mode
// transfert apres environ 3 minutes, il faut garder du temps pour l'envoi.
var (
	dureeMaxVerification = 30 * time.Second
	dureeMaxConfirmes    = 8 * time.Second // liste deja confirmee
)

func ficMediasConfirmes(mac string) string { return dirCacheBoite(mac) + "/medias-confirmes.txt" }

func empreinteListe(clair []byte) string {
	h := sha256.Sum256(clair)
	return hex.EncodeToString(h[:])
}

func mediasConfirmes(mac string, clair []byte) bool {
	d, err := store.Load(ficMediasConfirmes(mac))
	return err == nil && string(d) == empreinteListe(clair)
}

func noterMediasConfirmes(mac string, clair []byte) {
	if err := store.Save(ficMediasConfirmes(mac), []byte(empreinteListe(clair))); err != nil {
		log.Printf("publication %s : medias confirmes non notes (%v)", mac, err)
	}
}
