package app

import (
	"bytes"
	"errors"
	"log"
	"time"

	"github.com/louis49/merlinus/internal/device"
)

// Coupure pendant une publication. Un gros envoi dure des dizaines de minutes et
// le point d'acces de la boite peut disparaitre un instant : plutot que
// d'abandonner, on attend son retour et on reprend au fichier interrompu. Un
// REFUS de la boite (statut d'erreur) n'est pas une coupure et n'est pas repris.

var (
	// attenteRetour : patience apres une coupure. Large : il faut parfois remettre
	// la boite en mode synchronisation et rejoindre son Wi-Fi a la main.
	attenteRetour = 10 * time.Minute
	// pauseRetour : entre deux essais de reconnexion.
	pauseRetour = 2 * time.Second
	// intervalleSigne : signe de vie (op2) entre deux fichiers. La vraie boite
	// quitte le mode transfert apres environ 3 minutes d'envoi ; d'autres outils la
	// pinguent toutes les 10 s pour garder la liaison. Effet sur ce delai : a
	// confirmer en reel, et sans risque sinon.
	intervalleSigne = 10 * time.Second
)

// maxCoupures : coupures de suite sur un meme fichier avant d'abandonner.
const maxCoupures = 5

// noterBatterie journalise l'etat de la batterie : une boite qui coupe a
// intervalles reguliers peut se mettre en veille, ou manquer d'energie.
func noterBatterie(c *device.Client, mac string) {
	b, err := c.Battery()
	if err != nil {
		log.Printf("publication %s : batterie illisible (%v)", mac, err)
		return
	}
	log.Printf("publication %s : batterie a %d %%, en charge : %t", mac, b.Niveau, b.EnCharge)
}

// attendreRetour attend que la boite mac reponde a nouveau, apres une coupure.
// connues : playlists (en clair) que la boite peut legitimement porter a ce
// stade. Une autre signifie qu'une autre application l'a modifiee pendant
// l'absence : continuer effacerait ce changement, il faut refaire la fusion.
// arretPossible : faux une fois la nouvelle liste partie (cf. ArreterSynchro).
func (a *App) attendreRetour(c *device.Client, mac string, arretPossible bool, connues ...[]byte) error {
	debut := time.Now()
	for essais := 1; ; essais++ {
		if arretPossible {
			if err := a.siArret(mac); err != nil {
				return err
			}
		}
		c.SetTimeout(5 * time.Second)
		err := c.Ping() // ouvre une connexion neuve et verifie l'identite
		if errors.Is(err, device.ErrAutreBoite) {
			log.Printf("publication %s : reprise abandonnee (%v)", mac, err)
			return errIHM("err_autre_boite_anonyme")
		}
		if err == nil {
			// Une mise a jour a pu etre installee pendant l'absence.
			c.SetTimeout(15 * time.Second)
			if err = a.controlerEcriture(c, mac); err != nil && !c.Rompue() {
				log.Printf("publication %s : reprise abandonnee (%v)", mac, err)
				return err
			}
		}
		if err == nil {
			var clair []byte
			if _, clair, err = a.lirePlaylistBoite(c); err == nil {
				for _, connue := range connues {
					if bytes.Equal(clair, connue) {
						log.Printf("publication %s : boite de retour apres %s (%d essai(s)), reprise", mac, time.Since(debut).Round(time.Second), essais)
						noterBatterie(c, mac)
						return nil
					}
				}
				log.Printf("publication %s : liste de la boite changee pendant la coupure, reprise abandonnee", mac)
				return errIHM("err_envoi_echoue")
			}
		}
		if time.Since(debut) >= attenteRetour {
			log.Printf("publication %s : boite toujours absente apres %s (%v)", mac, time.Since(debut).Round(time.Second), err)
			return errIHM("err_envoi_echoue")
		}
		time.Sleep(pauseRetour)
	}
}
