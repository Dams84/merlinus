package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"

	"github.com/louis49/merlinus/internal/device"
	"github.com/louis49/merlinus/internal/playlist"
	"github.com/louis49/merlinus/internal/store"
)

// firmwareMinimum : seule version validee en reel (format pl.bin / pl_enc.bin de
// 96 octets, chiffrement, clean_sd.cmd). Les versions anterieures (ex. 2.1.16,
// issue #2) ne publient pas de playlist lisible par Merlinus.
var firmwareMinimum = device.Firmware{Major: 2, Minor: 1, Patch: 23}

// controlerFirmware lit la version (op5) d'une boite a associer. Bloquant si la
// version est illisible ou anterieure au minimum ; une version plus recente est
// acceptee (non testee : simple ligne de journal) car l'association ne fait que
// lire : l'accord est demande a la premiere ecriture (controlerEcriture).
func controlerFirmware(c *device.Client) (device.Firmware, error) {
	v, err := c.FirmwareVersion()
	if err != nil {
		return v, errDetail("err_firmware_illisible", err)
	}
	switch v.Comparer(firmwareMinimum) {
	case -1:
		return v, errIHM("err_firmware_ancien", "version", v.String(), "minimum", firmwareMinimum.String())
	case 1:
		log.Printf("firmware %s plus recent que la version validee %s : poursuite", v, firmwareMinimum)
	}
	return v, nil
}

// firmwareAccepte lit la version de la boite mac (op5) et dit si Merlinus peut y
// ecrire : version validee, ou acceptee par l'utilisateur pour cette boite.
func (a *App) firmwareAccepte(c *device.Client, mac string) (device.Firmware, bool, error) {
	v, err := c.FirmwareVersion()
	if err != nil {
		return v, false, err
	}
	if v == firmwareMinimum {
		return v, true, nil
	}
	for _, m := range a.lireRegistre() {
		if memeMAC(m.MAC, mac) {
			return v, m.FirmwareAccepte == v.String(), nil
		}
	}
	return v, false, nil
}

// controlerEcriture refuse d'ecrire sur une version ni validee ni acceptee : une
// mise a jour de l'editeur a pu changer le format de la liste ou le protocole.
// La liste est d'abord relue (lecture seule) : si Merlinus la comprend encore,
// err_firmware_nouveau, que l'IHM propose d'accepter (AccepterFirmware) ; sinon
// err_firmware_liste, sans recours.
func (a *App) controlerEcriture(c *device.Client, mac string) error {
	v, accepte, err := a.firmwareAccepte(c, mac)
	if err != nil {
		log.Printf("ecriture %s refusee : version illisible (%v)", mac, err)
		return errDetail("err_firmware_illisible_ecriture", err)
	}
	if accepte {
		return nil
	}
	if v.Comparer(firmwareMinimum) < 0 {
		log.Printf("ecriture %s refusee : version %s trop ancienne", mac, v)
		return errIHM("err_firmware_ancien", "version", v.String(), "minimum", firmwareMinimum.String())
	}
	items, _, err := a.lirePlaylistBoite(c)
	if err != nil && c.Rompue() {
		return errDetail("err_lecture_playlist", err) // coupure : ne dit rien du format
	}
	if err == nil {
		err = listeCoherente(items, uuidsConnus(mac))
	}
	if err != nil {
		log.Printf("ecriture %s refusee : version %s, liste non comprise (%v)", mac, v, err)
		return errIHM("err_firmware_liste", "version", v.String(), "detail", err.Error())
	}
	log.Printf("ecriture %s suspendue : version %s non validee, liste lisible, accord demande", mac, v)
	return errIHM("err_firmware_nouveau", "version", v.String(), "validee", firmwareMinimum.String())
}

// AccepterFirmware note l'accord de l'utilisateur pour ecrire sur la boite mac
// dans cette version precise. Une autre version redemandera.
func (a *App) AccepterFirmware(mac, version string) error {
	log.Printf("version %s acceptee par l'utilisateur pour %s", version, mac)
	return a.majBoite(mac, func(m *BoiteMeta) { m.Firmware, m.FirmwareAccepte = version, version })
}

// uuidsConnus : contenus de la boite a la derniere lecture (vide si aucune).
func uuidsConnus(mac string) map[string]bool {
	var arbre []*playlist.Node
	if d, err := store.Load(ficArbre(mac)); err == nil {
		_ = json.Unmarshal(d, &arbre) // abime : comparaison impossible, le reste suffit
	}
	return playlist.UUIDs(arbre)
}

// listeCoherente verifie qu'une liste decodee a un sens. Un decodage "reussi" ne
// prouve rien : un format modifie, de taille compatible, donnerait des valeurs
// quelconques. Exige : chaque enregistrement rattache a la racine, des
// identifiants valides, au moins une histoire, et au moins un contenu deja connu
// (si Merlinus en connait).
func listeCoherente(items []playlist.Item, connus map[string]bool) error {
	arbre, err := playlist.BuildTree(items)
	if err != nil {
		return err
	}
	if err := playlist.VerifierUUIDs(arbre); err != nil {
		return err
	}
	places, commun := 0, len(connus) == 0
	playlist.Parcourir(arbre, func(n, _ *playlist.Node) {
		places++
		commun = commun || connus[n.UUID]
	})
	switch {
	case places != len(items)-1:
		return fmt.Errorf("%d enregistrements sur %d hors de l'arbre", len(items)-1-places, len(items))
	case len(playlist.Histoires(arbre)) == 0:
		return errors.New("aucune histoire")
	case !commun:
		return errors.New("aucun contenu deja connu")
	}
	return nil
}
