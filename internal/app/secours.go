package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"

	"github.com/louis49/merlinus/internal/store"
)

// Fichiers precieux en double : chaque ecriture pose le fichier, puis une copie
// de secours identique, relue quand le premier est absent ou abime (coupure de
// courant, disque plein). Un fichier abime sans copie valide est une ERREUR,
// jamais un contenu vide : le prendre pour vide le ferait ecraser.

// chargerJSON lit fic, sinon secours. nil sans erreur si aucun des deux n'existe.
func chargerJSON(fic, secours string) ([]byte, error) {
	d, err := lireJSONValide(fic)
	if err == nil && d != nil {
		return d, nil
	}
	s, errSecours := lireJSONValide(secours)
	if errSecours == nil && s != nil {
		log.Printf("%s absent ou abime (%v) : copie de secours utilisee", fic, err)
		return s, nil
	}
	return nil, errors.Join(err, errSecours)
}

// lireJSONValide : contenu d'un fichier JSON, nil s'il n'existe pas.
func lireJSONValide(fic string) ([]byte, error) {
	d, err := store.Load(fic)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !json.Valid(d) {
		return nil, fmt.Errorf("%s abime (JSON invalide)", fic)
	}
	return d, nil
}

// sauverAvecSecours ecrit fic, puis sa copie (non bloquante).
func sauverAvecSecours(fic, secours string, d []byte) error {
	if err := store.Save(fic, d); err != nil {
		return err
	}
	if err := store.Save(secours, d); err != nil {
		log.Printf("%s non ecrit (%v)", secours, err)
	}
	return nil
}
