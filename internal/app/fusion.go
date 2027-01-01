package app

// Fusion de l'arbre local avec l'arbre relu sur la boite, avant publication.
//
// L'app officielle publie une liste complete qui ignore les ajouts de Merlinus,
// puis efface leurs fichiers (clean_sd.cmd). Publier l'arbre local tel quel
// effacerait ses nouveautes ; publier celui de la boite perdrait nos ajouts.
// Regles, l'arbre local donnant l'ordre, les titres et les rangements :
//   - present seulement sur la boite : nouveaute officielle, inseree a sa place ;
//   - present seulement localement : garde si c'est un ajout de Merlinus (ses
//     medias sont en bibliotheque) ou s'il contient encore quelque chose, sinon
//     c'est un contenu retire par l'app officielle, qui n'a plus d'audio : oublie ;
//   - un retrait demande (_rem) ne vaut que pour ce que l'utilisateur a vu : une
//     nouveaute arrivee entre-temps dans une serie retiree est conservee.
//
// Fonctions pures : l'acces au disque passe par sourcesFusion.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/louis49/merlinus/internal/device"
	"github.com/louis49/merlinus/internal/library"
	"github.com/louis49/merlinus/internal/playlist"
	"github.com/louis49/merlinus/internal/store"
)

// evtSyncBilan : ce que la synchronisation a fusionne (payload BilanSync), emis
// apres une publication reussie.
const evtSyncBilan = "sync:bilan"

// BilanSync : nombre d'histoires concernees par la fusion.
type BilanSync struct {
	Nouveautes int `json:"nouveautes"` // ajoutees par l'app officielle, conservees
	Retablies  int `json:"retablies"`  // remises sur la boite (liste ou audio)
	Retirees   int `json:"retirees"`   // retirees par l'app officielle, oubliees ici
}

// fusion : arbre de travail fusionne et uuid concernes.
type fusion struct {
	arbre      []wNode
	nouveautes map[string]bool // histoires de la boite inconnues jusque-la
	retablies  map[string]bool // histoires locales que la boite n'a plus
	retirees   map[string]bool // histoires officielles disparues de la boite
	change     bool            // noeud ajoute (conteneur compris) : relever images et tailles
}

// bilan compte les histoires concernees. medias : fichiers renvoyes parce que la
// boite ne les avait plus ; un audio perdu compte meme si la liste citait encore
// son histoire (.aac efface par clean_sd).
func (f fusion) bilan(medias map[string]bool) BilanSync {
	remises := map[string]bool{}
	for u := range f.retablies {
		remises[u] = true
	}
	for nom := range medias {
		if u, ext, _ := strings.Cut(nom, "."); ext != "jpg" {
			remises[u] = true
		}
	}
	return BilanSync{Nouveautes: len(f.nouveautes), Retablies: len(remises), Retirees: len(f.retirees)}
}

// sourcesFusion : ce que la fusion doit savoir du PC.
type sourcesFusion struct {
	ajout func(w wNode) bool       // medias en bibliotheque : ajout de Merlinus
	image func(uuid string) string // illustration a renvoyer (data URL), "" : celle de la bibliotheque
}

// sourcesBoite : sourcesFusion d'apres la bibliotheque et le cache d'affichage.
func sourcesBoite(mac string) sourcesFusion {
	return sourcesFusion{
		ajout: func(w wNode) bool {
			if w.Child == nil {
				return library.ExtensionAudio(w.UUID) != ""
			}
			return store.Has(library.CheminIllustration(w.UUID))
		},
		// L'illustration d'une categorie, ou celle choisie pour une histoire, n'est
		// gardee que dans le cache d'affichage.
		image: func(uuid string) string {
			vue, err := store.Load(cheminAffichage(mac, uuid))
			if err != nil || len(vue) == 0 {
				if !store.Has(library.CheminIllustration(uuid)) {
					log.Printf("publication %s : illustration de %s introuvable, non renvoyee", mac, uuid)
				}
				return ""
			}
			if bib, err := store.Load(library.CheminIllustration(uuid)); err == nil && bytes.Equal(bib, vue) {
				return ""
			}
			return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(vue)
		},
	}
}

// fusionner applique les regles ci-dessus a l'arbre local (travail en cours, ou
// dernier arbre connu) et a l'arbre de la boite.
func fusionner(local []wNode, reel []*playlist.Node, src sourcesFusion) fusion {
	f := fusion{nouveautes: map[string]bool{}, retablies: map[string]bool{}, retirees: map[string]bool{}}
	surBoite := playlist.UUIDs(reel)
	radioBoite := uuidConteneurWebradio(reel)

	retablir := func(w *wNode) {
		if w.Img == "" {
			w.Img = src.image(w.UUID)
		}
	}
	var garder func(ns []wNode, radio bool) []wNode
	garder = func(ns []wNode, radio bool) []wNode {
		out := []wNode{}
		for _, w := range ns {
			if w.Rem {
				out = append(out, w)
				continue
			}
			absent := !surBoite[w.UUID] && !w.New
			sousRadio := radio || w.Webradio != 0
			if w.Child != nil {
				if absent && !radio && w.Webradio != 0 && radioBoite != "" {
					continue // la boite a sa propre branche radio : elle la remplace
				}
				enfants := garder(*w.Child, sousRadio)
				if absent && !sousRadio && len(enfants) == 0 && !src.ajout(w) {
					continue
				}
				w.Child = &enfants
				if absent && len(enfants) > 0 && !slices.ContainsFunc(enfants, func(e wNode) bool { return !e.Rem }) {
					w.Rem = true // il n'y reste que des retraits demandes
				}
			} else if absent && !sousRadio {
				if !src.ajout(w) {
					f.retirees[w.UUID] = true
					continue
				}
				f.retablies[w.UUID] = true
			}
			if absent && !w.Rem {
				retablir(&w)
			}
			out = append(out, w)
		}
		return out
	}
	racine := garder(slices.DeleteFunc(slices.Clone(local), func(w wNode) bool {
		return playlist.EstCategorieSysteme(titreTravail(w)) // reinjectees depuis la boite
	}), false)

	f.arbre = f.inserer(racine, reel)
	return f
}

// insertion : un noeud de la boite a placer apres son voisin d'origine.
type insertion struct {
	apres string // uuid du precedent dans la liste de la boite, "" : en tete
	noeud wNode
}

// inserer place dans l'arbre local les noeuds de la boite qu'il ne connait pas.
func (f *fusion) inserer(racine []wNode, reel []*playlist.Node) []wNode {
	connus, retires := map[string]bool{}, map[string]bool{}
	aRadio := false
	var indexer func(ns []wNode, rem bool)
	indexer = func(ns []wNode, rem bool) {
		for _, w := range ns {
			connus[w.UUID] = true
			if rem || w.Rem {
				retires[w.UUID] = true
			}
			aRadio = aRadio || w.Webradio != 0
			if w.Child != nil {
				indexer(*w.Child, rem || w.Rem)
			}
		}
	}
	indexer(racine, false)

	parParent := map[string][]insertion{} // "" : racine
	var visiter func(ns []*playlist.Node, parent string)
	// copier : un noeud nouveau et son contenu. Les conteneurs deja connus restent
	// la ou l'utilisateur les a ranges (on n'y cherche que des nouveautes).
	var copier func(n *playlist.Node) wNode
	copier = func(n *playlist.Node) wNode {
		f.change = true
		w := wNode{UUID: n.UUID, Title: n.Title, AddTime: n.AddTimeUnix, LimitTime: n.LimitTime, Favorite: n.Favorite, Webradio: n.Webradio}
		if n.Children == nil {
			if !connus[n.UUID] {
				f.nouveautes[n.UUID] = true
			}
			return w
		}
		enfants := []wNode{}
		for _, c := range n.Children {
			switch {
			case retires[c.UUID]:
			case connus[c.UUID] && c.Children != nil:
				visiter(c.Children, c.UUID)
			default:
				enfants = append(enfants, copier(c))
			}
		}
		w.Child = &enfants
		return w
	}
	visiter = func(ns []*playlist.Node, parent string) {
		precedent := ""
		for _, n := range ns {
			if parent == "" && playlist.EstCategorieSysteme(n.Title) {
				continue
			}
			switch {
			case n.Webradio != 0 && aRadio:
				// L'IHM remplace toute la branche radio par le catalogue a jour : une
				// station absente de l'arbre local n'est pas une nouveaute.
			case !connus[n.UUID]:
				parParent[parent] = append(parParent[parent], insertion{apres: precedent, noeud: copier(n)})
			case n.Children != nil:
				visiter(n.Children, n.UUID)
			}
			precedent = n.UUID
		}
	}
	visiter(reel, "")

	var concerne func(w wNode) bool // une nouveaute arrive sous w
	concerne = func(w wNode) bool {
		return len(parParent[w.UUID]) > 0 || (w.Child != nil && slices.ContainsFunc(*w.Child, concerne))
	}
	var placer func(ns []wNode, parent string) []wNode
	placer = func(ns []wNode, parent string) []wNode {
		out := slices.Clone(ns)
		for i := range out {
			if out[i].Child == nil || !concerne(out[i]) {
				continue
			}
			enfants := slices.Clone(*out[i].Child)
			if out[i].Rem { // le retrait ne vaut que pour ce qui etait connu
				out[i].Rem = false
				for j := range enfants {
					enfants[j].Rem = true
				}
			}
			enfants = placer(enfants, out[i].UUID)
			out[i].Child = &enfants
		}
		for _, ins := range parParent[parent] {
			pos := len(out)
			if ins.apres == "" {
				pos = 0
			} else if i := slices.IndexFunc(out, func(w wNode) bool { return w.UUID == ins.apres }); i >= 0 {
				pos = i + 1
			}
			out = slices.Insert(out, pos, ins.noeud)
		}
		delete(parParent, parent) // conteneur en double dans l'arbre : une seule fois
		return out
	}
	return placer(racine, "")
}

// fusionnerAvecBoite prepare le travail a publier (JSON) : travail en cours, ou
// dernier arbre connu si retablir est vrai et que rien n'est en attente. Sans
// l'un ni l'autre, renvoie nil : republication a l'identique.
func fusionnerAvecBoite(mac string, travailJSON []byte, reel []*playlist.Node, retablir bool) ([]byte, fusion, error) {
	source := travailJSON
	if len(source) == 0 && retablir {
		var err error
		if source, err = lireJSONValide(ficArbre(mac)); err != nil {
			return nil, fusion{}, errDetail("err_lecture_editions", err)
		}
	}
	if len(source) == 0 {
		return nil, fusion{}, nil
	}
	var local []wNode
	if err := json.Unmarshal(source, &local); err != nil {
		return nil, fusion{}, errDetail("err_lecture_editions", err)
	}
	f := fusionner(local, reel, sourcesBoite(mac))
	d, err := json.Marshal(f.arbre)
	if err != nil {
		return nil, fusion{}, errDetail("err_preparation_editions", fmt.Errorf("fusion : %w", err))
	}
	if len(f.nouveautes)+len(f.retablies)+len(f.retirees) > 0 || f.change {
		log.Printf("publication %s : fusion avec la boite, %d histoire(s) officielle(s) nouvelle(s), %d ajout(s) a retablir, %d histoire(s) retiree(s) par l'app officielle",
			mac, len(f.nouveautes), len(f.retablies), len(f.retirees))
	}
	return d, f, nil
}

// RetablirAjouts remet sur la boite les ajouts de Merlinus que l'app officielle
// a retires, en gardant ses nouveautes. Les modifications en attente partent
// avec. Meme deroulement que PublierEditions.
func (a *App) RetablirAjouts(mac string) error { return a.publier(mac, true) }

// releverContenu complete l'etat local (illustrations, tailles) quand la fusion
// a trouve des contenus que Merlinus n'avait jamais lus. Non bloquant.
func (a *App) releverContenu(c *device.Client, mac string, arbre []*playlist.Node) {
	a.cacherImagesArbre(c, arbre, mac)
	fichiers, err := c.ListerFichiers(nil)
	if err != nil {
		log.Printf("publication %s : inventaire des fichiers indisponible (%v)", mac, err)
		return
	}
	if st := a.noterStockage(c, mac); st != nil {
		a.enregistrerTailles(mac, fichiers, st.Total, st.Libre)
	}
}
