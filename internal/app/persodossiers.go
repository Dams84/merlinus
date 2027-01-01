package app

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"strings"

	"github.com/louis49/merlinus/internal/store"
)

// Dossiers de "Mes histoires" : un rangement LOCAL des histoires perso, sur deux
// niveaux (dossier, sous-dossier). L'arbre des boites n'en sait rien. Registre a
// part, et non dans perso.json : une version de Merlinus qui ne connait pas les
// dossiers reecrit perso.json sans les champs inconnus, et perdrait le rangement.

// ficDossiersPerso : dossiers, et dossier de chaque histoire rangee.
const ficDossiersPerso = "travail/perso-dossiers.json"

// maxNomDossier : longueur d'un nom de dossier, en caracteres.
const maxNomDossier = 63

// DossierPerso : un dossier ; Parent vide = premier niveau.
type DossierPerso struct {
	ID     string `json:"id"`
	Nom    string `json:"nom"`
	Parent string `json:"parent"`
}

type registreDossiers struct {
	Dossiers []DossierPerso `json:"dossiers"`
	// Rangement : uuid d'histoire -> id de dossier. Absente = a ranger.
	Rangement map[string]string `json:"rangement"`
}

func (r *registreDossiers) trouver(id string) *DossierPerso {
	for i := range r.Dossiers {
		if r.Dossiers[i].ID == id {
			return &r.Dossiers[i]
		}
	}
	return nil
}

// nomLibre valide un nom de dossier : non vide, pas trop long, unique parmi ses
// voisins (sauf = id du dossier renomme).
func (r *registreDossiers) nomLibre(nom, parent, sauf string) (string, error) {
	nom = strings.TrimSpace(nom)
	if nom == "" {
		return "", errIHM("err_dossier_nom_vide")
	}
	if len([]rune(nom)) > maxNomDossier {
		return "", errIHM("err_dossier_nom_long", "max", maxNomDossier)
	}
	for _, d := range r.Dossiers {
		if d.ID != sauf && d.Parent == parent && strings.EqualFold(d.Nom, nom) {
			return "", errIHM("err_dossier_existe", "nom", d.Nom)
		}
	}
	return nom, nil
}

// lireDossiers lit le registre. Absent = vide. Illisible = ERREUR : le prendre
// pour vide ferait ecraser tout le rangement a la premiere modification.
// Appelant : muPerso pris.
func lireDossiers() (*registreDossiers, error) {
	r := &registreDossiers{}
	d, err := store.Load(ficDossiersPerso)
	if err == nil {
		err = json.Unmarshal(d, r)
	} else if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if err != nil {
		log.Printf("dossiers perso : registre illisible, rien n'est modifie (%v)", err)
		return nil, errDetail("err_dossier_illisible", err)
	}
	if r.Dossiers == nil {
		r.Dossiers = []DossierPerso{}
	}
	if r.Rangement == nil {
		r.Rangement = map[string]string{}
	}
	return r, nil
}

// modifierDossiers : lecture, mutation, ecriture, sous verrou. Une mutation en
// erreur n'ecrit rien.
func (a *App) modifierDossiers(mutation func(*registreDossiers) error) error {
	a.muPerso.Lock()
	defer a.muPerso.Unlock()
	return modifierDossiersVerrouille(mutation)
}

// modifierDossiersVerrouille : idem, muPerso deja pris par l'appelant.
func modifierDossiersVerrouille(mutation func(*registreDossiers) error) error {
	r, err := lireDossiers()
	if err != nil {
		return err
	}
	if err := mutation(r); err != nil {
		return err
	}
	d, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return store.Save(ficDossiersPerso, d)
}

// ListerDossiersPerso renvoie les dossiers, dans l'ordre de creation.
func (a *App) ListerDossiersPerso() ([]DossierPerso, error) {
	a.muPerso.Lock()
	defer a.muPerso.Unlock()
	r, err := lireDossiers()
	if err != nil {
		return nil, err
	}
	return r.Dossiers, nil
}

// CreerDossierPerso cree un dossier (parent vide) ou un sous-dossier, et renvoie
// son identifiant.
func (a *App) CreerDossierPerso(nom, parent string) (string, error) {
	id := rand.Text()
	err := a.modifierDossiers(func(r *registreDossiers) error {
		if parent != "" {
			p := r.trouver(parent)
			if p == nil {
				return errIHM("err_dossier_absent")
			}
			if p.Parent != "" {
				return errIHM("err_dossier_niveau")
			}
		}
		n, err := r.nomLibre(nom, parent, "")
		if err != nil {
			return err
		}
		r.Dossiers = append(r.Dossiers, DossierPerso{ID: id, Nom: n, Parent: parent})
		return nil
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

// RenommerDossierPerso change le nom d'un dossier.
func (a *App) RenommerDossierPerso(id, nom string) error {
	return a.modifierDossiers(func(r *registreDossiers) error {
		d := r.trouver(id)
		if d == nil {
			return errIHM("err_dossier_absent")
		}
		n, err := r.nomLibre(nom, d.Parent, id)
		if err != nil {
			return err
		}
		d.Nom = n
		return nil
	})
}

// SupprimerDossierPerso retire un dossier et ses sous-dossiers. AUCUNE histoire
// n'est supprimee : elles remontent dans le dossier parent, ou redeviennent a
// ranger.
func (a *App) SupprimerDossierPerso(id string) error {
	return a.modifierDossiers(func(r *registreDossiers) error {
		d := r.trouver(id)
		if d == nil {
			return errIHM("err_dossier_absent")
		}
		parent := d.Parent
		retires := map[string]bool{}
		reste := make([]DossierPerso, 0, len(r.Dossiers))
		for _, x := range r.Dossiers {
			if x.ID == id || x.Parent == id {
				retires[x.ID] = true
			} else {
				reste = append(reste, x)
			}
		}
		r.Dossiers = reste
		for u, dos := range r.Rangement {
			if !retires[dos] {
				continue
			}
			if parent == "" {
				delete(r.Rangement, u)
			} else {
				r.Rangement[u] = parent
			}
		}
		return nil
	})
}

// RangerHistoiresPerso place des histoires dans un dossier ; vide = a ranger.
func (a *App) RangerHistoiresPerso(uuids []string, dossier string) error {
	for _, u := range uuids {
		if err := uuidMediaValide(u); err != nil {
			return err
		}
	}
	return a.modifierDossiers(func(r *registreDossiers) error {
		if dossier != "" && r.trouver(dossier) == nil {
			return errIHM("err_dossier_absent")
		}
		for _, u := range uuids {
			if dossier == "" {
				delete(r.Rangement, u)
			} else {
				r.Rangement[u] = dossier
			}
		}
		return nil
	})
}

// rangerNouvelle place une histoire qui vient d'etre importee. Deja rangee
// (re-import du meme fichier), elle ne bouge pas ; dossier supprime entre-temps,
// elle reste a ranger.
func (a *App) rangerNouvelle(uuid, dossier string) error {
	if dossier == "" {
		return nil
	}
	return a.modifierDossiers(func(r *registreDossiers) error {
		if r.Rangement[uuid] == "" && r.trouver(dossier) != nil {
			r.Rangement[uuid] = dossier
		}
		return nil
	})
}
