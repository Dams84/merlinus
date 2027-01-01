package app

import (
	"log"
	"strings"

	"github.com/louis49/merlinus/internal/images"
	"github.com/louis49/merlinus/internal/library"
)

// Recherche d'illustrations sur internet pour "Mes histoires". Le Go propose,
// l'IHM fait valider, puis enregistre l'image choisie comme une image importee
// (/catimg la telecharge, DefinirIllustrationPerso la stocke).

var clientImages = images.New()

// ImagesProposees : resultat de la recherche pour une histoire.
type ImagesProposees struct {
	Terme     string            `json:"terme"` // mots cherches, modifiables dans l'IHM
	Candidats []images.Candidat `json:"candidats"`
	// Garder : le fichier audio contient deja sa propre image ; l'IHM ne
	// preselectionne alors rien a la place.
	Garder bool `json:"garder"`
	// Incomplet : une des sources n'a pas repondu.
	Incomplet bool `json:"incomplet"`
}

// ChercherImagesPerso cherche des illustrations pour une histoire. terme vide :
// d'apres son titre. complet : toutes les sources (histoire seule ou recherche
// modifiee), sinon la recherche courte des lots (cf. images.Chercher).
func (a *App) ChercherImagesPerso(uuid, terme string, complet bool) (ImagesProposees, error) {
	r := ImagesProposees{Candidats: []images.Candidat{}}
	if err := uuidMediaValide(uuid); err != nil {
		return r, err
	}
	repli := ""
	if terme = strings.TrimSpace(terme); terme == "" {
		l, err := a.lirePerso()
		if err != nil {
			return r, err
		}
		for _, h := range l {
			if h.UUID == uuid {
				terme = h.Titre
			}
		}
		e := library.LireEtiquettes(uuid)
		repli, r.Garder = e.Album, e.Image
	}
	r.Terme = images.Nettoyer(terme)
	c, incomplet, err := clientImages.Chercher(terme, repli, complet)
	if err != nil {
		log.Printf("images : recherche en echec : %v", err)
		return r, errDetail("err_images_recherche", err)
	}
	r.Candidats, r.Incomplet = c, incomplet
	return r, nil
}
