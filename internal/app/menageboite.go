package app

// Menage de la carte apres publication, fait par Merlinus (BUGS.md B2).
//
// clean_sd.cmd (le menage du firmware 2.1.23, appele par l'app officielle) ne
// reconnait comme medias d'un noeud que `<uuid>.mp3` et `<uuid>.jpg` : il
// efface donc les `<uuid>.aac` que l'arbre reference pourtant (m4a remuxes),
// que la boite sait lire. Merlinus ne l'appelle plus et supprime lui-meme,
// apres l'adoption du nouvel arbre, les seuls medias des noeuds RETIRES : uuid
// present dans l'arbre relu sur la boite en debut de publication, absent de
// l'arbre publie. Rien d'autre n'est touche (fichiers systeme, noms qui ne sont
// pas `<uuid>.<ext>`, orphelins anterieurs).
//
// Ce qui doit etre efface est note sur le PC AVANT l'adoption (ficAEffacer) et
// n'en sort qu'une fois son absence constatee : une coupure au mauvais moment ne
// laisse pas de fichiers perdus sur la carte, la synchronisation suivante finit.
//
// En contrepartie, la publication renvoie les medias de l'arbre que la boite
// n'a plus (effaces par un clean_sd anterieur) : voir mediasAVerifier.

import (
	"encoding/json"
	"log"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/louis49/merlinus/internal/device"
	"github.com/louis49/merlinus/internal/library"
	"github.com/louis49/merlinus/internal/playlist"
	"github.com/louis49/merlinus/internal/store"
)

// extMenage : seules extensions supprimees par le menage (medias d'un noeud).
var extMenage = []string{"mp3", "aac", "jpg"}

var reUUIDStrict = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

const uuidNul = "00000000-0000-0000-0000-000000000000"

// fichiersARetirer liste, triees, les medias a supprimer de la carte : pour
// chaque uuid de l'arbre d'avant absent de l'arbre d'apres, `<uuid>.mp3`,
// `<uuid>.aac` et `<uuid>.jpg`. Un uuid encore reference ailleurs (deplace, en
// double dans "Derniers ajouts") est garde, casse ignoree ; un identifiant qui
// n'est pas un uuid canonique en minuscules (ou l'uuid nul de la racine) est
// ignore : dans le doute, on ne supprime pas.
func fichiersARetirer(avant, apres map[string]bool) []string {
	garde := map[string]bool{}
	for u := range apres {
		garde[strings.ToLower(u)] = true
	}
	var noms []string
	for u := range avant {
		if garde[u] || u == uuidNul || !reUUIDStrict.MatchString(u) {
			continue
		}
		for _, ext := range extMenage {
			noms = append(noms, u+"."+ext)
		}
	}
	sort.Strings(noms)
	return noms
}

// ficAEffacer : medias que la boite ne reference plus et qui restent a effacer.
func ficAEffacer(mac string) string { return dirTravailBoite(mac) + "/a-effacer.json" }

func lireEffacements(mac string) []string {
	var noms []string
	if d, err := store.Load(ficAEffacer(mac)); err == nil {
		_ = json.Unmarshal(d, &noms) // abime : des orphelins restent, rien n'est efface a tort
	}
	return noms
}

func noterEffacements(mac string, noms []string) {
	if len(noms) == 0 {
		_ = store.Remove(ficAEffacer(mac))
		return
	}
	d, err := json.Marshal(noms)
	if err == nil {
		err = store.Save(ficAEffacer(mac), d)
	}
	if err != nil {
		log.Printf("publication %s : effacements a faire non notes (%v)", mac, err)
	}
}

// effacementsAFaire : medias des noeuds retires par cette publication, plus ceux
// qu'une publication precedente n'a pas pu effacer. Un media redevenu utile
// (histoire remise entre-temps) en est toujours exclu.
func effacementsAFaire(mac string, avant, apres map[string]bool) []string {
	garde := map[string]bool{}
	for u := range apres {
		garde[strings.ToLower(u)] = true
	}
	noms := fichiersARetirer(avant, apres)
	for _, nom := range lireEffacements(mac) {
		u, ext, _ := strings.Cut(nom, ".")
		if reUUIDStrict.MatchString(u) && u != uuidNul && slices.Contains(extMenage, ext) && !garde[u] {
			noms = append(noms, nom)
		}
	}
	slices.Sort(noms)
	return slices.Compact(noms)
}

// EffacementsEnAttente indique que la derniere synchronisation n'a pas pu finir
// de liberer la place des histoires retirees : en relancer une suffit.
func (a *App) EffacementsEnAttente(mac string) bool { return len(lireEffacements(mac)) > 0 }

// retirerMedias supprime noms de la carte (op15, absence verifiee par op31).
// Non bloquant : la publication est deja faite, un echec sera repris par la
// suivante. Arret des que la boite ne repond plus : sinon chaque fichier
// attendrait son propre delai. Renvoie les noms dont l'absence est confirmee.
func retirerMedias(c *device.Client, mac string, noms []string) map[string]bool {
	absents := map[string]bool{}
	echecs := 0
	for _, nom := range noms {
		if err := c.SupprimerFichierVerifie(nom); err != nil {
			echecs++
			log.Printf("publication %s : suppression de %s non faite (%v)", mac, nom, err)
			if c.Rompue() && c.Ping() != nil {
				break // liaison perdue, et pas retablie
			}
			continue
		}
		absents[nom] = true
	}
	log.Printf("publication %s : menage, %d noeud(s) retire(s), %d fichier(s) verifies absents, %d echec(s)",
		mac, len(noms)/len(extMenage), len(absents), echecs)
	return absents
}

// mediasAVerifier liste, triees, les medias de l'arbre publie presents en
// bibliotheque, hors contenus nouveaux (deja envoyes) : audio des histoires,
// illustrations. Leur presence sur la boite est verifiee a chaque publication :
// un clean_sd (Merlinus avant B2, ou l'app officielle) a pu les effacer.
func mediasAVerifier(publie []*playlist.Node, nouveaux []string) []string {
	neufs := map[string]bool{}
	for _, u := range nouveaux {
		neufs[u] = true
	}
	var out []string
	for u := range playlist.Histoires(publie) {
		if ext := library.ExtensionAudio(u); ext != "" && !neufs[u] {
			out = append(out, u+"."+ext)
		}
	}
	for u := range playlist.UUIDs(publie) {
		if !neufs[u] && store.Has(library.CheminIllustration(u)) {
			out = append(out, u+".jpg")
		}
	}
	sort.Strings(out)
	return out
}
