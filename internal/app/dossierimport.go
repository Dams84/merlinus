package app

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/louis49/merlinus/internal/store"
)

// Dossier de depart du selecteur d'import. Sans lui, Windows rouvre le dernier
// dossier utilise par l'application, qui peut etre un lecteur reseau absent :
// l'interface attend alors son delai d'expiration.

const ficImport = "travail/import.json"

// delaiDossier : au-dela, le dossier memorise est juge inaccessible.
const delaiDossier = 500 * time.Millisecond

type prefsImport struct {
	Dossier string `json:"dossier"`
}

// dossierImport : dossier du dernier import s'il repond vite, sinon
// Telechargements, sinon le dossier personnel ("" si rien ne convient).
func dossierImport() string {
	var p prefsImport
	if d, err := store.Load(ficImport); err == nil {
		_ = json.Unmarshal(d, &p)
	}
	candidats := []string{p.Dossier}
	if h, err := os.UserHomeDir(); err == nil {
		candidats = append(candidats, filepath.Join(h, "Downloads"), h)
	}
	return premierDossier(candidats, estDossier, delaiDossier)
}

// premierDossier renvoie le premier candidat que existe() confirme avant delai.
// Un candidat muet est abandonne (sa verification finit seule en arriere-plan).
func premierDossier(candidats []string, existe func(string) bool, delai time.Duration) string {
	for _, c := range candidats {
		if c == "" {
			continue
		}
		ok := make(chan bool, 1)
		go func() { ok <- existe(c) }()
		select {
		case v := <-ok:
			if v {
				return c
			}
		case <-time.After(delai):
			log.Printf("import : dossier memorise sans reponse apres %v, ignore", delai)
		}
	}
	return ""
}

func estDossier(c string) bool {
	st, err := os.Stat(c)
	return err == nil && st.IsDir()
}

func memoriserDossierImport(dossier string) {
	if d, err := json.Marshal(prefsImport{Dossier: dossier}); err == nil {
		_ = store.Save(ficImport, d)
	}
}
