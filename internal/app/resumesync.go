package app

// Resume de la prochaine synchronisation (ce que l'utilisateur valide avant
// d'ecrire sur la boite), debit retenu pour en estimer la duree, et arret
// demande pendant l'envoi.

import (
	"encoding/json"
	"log"
	"slices"
	"time"

	"github.com/louis49/merlinus/internal/library"
	"github.com/louis49/merlinus/internal/playlist"
	"github.com/louis49/merlinus/internal/store"
)

// HistoireResume : une histoire ajoutee ou retiree.
type HistoireResume struct {
	Titre  string `json:"titre"`
	Parent string `json:"parent"` // serie ou categorie qui la contient
	Octets int64  `json:"octets"`
}

// ResumeSync : ce que la prochaine publication changera sur la boite.
type ResumeSync struct {
	Ajouts   []HistoireResume `json:"ajouts"`
	Retraits []HistoireResume `json:"retraits"`

	DossiersAjoutes int  `json:"dossiersAjoutes"` // categories et series
	DossiersRetires int  `json:"dossiersRetires"`
	Renommages      int  `json:"renommages"`
	Illustrations   int  `json:"illustrations"` // images changees, hors contenus ajoutes
	Deplacements    bool `json:"deplacements"`  // ordre ou rangement modifie
	Radios          bool `json:"radios"`        // stations webradio ajoutees ou retirees
	Menage          bool `json:"menage"`        // place a liberer, restee d'une synchro precedente

	OctetsAjout   int64 `json:"octetsAjout"`
	OctetsRetrait int64 `json:"octetsRetrait"`
	OctetsEnvoi   int64 `json:"octetsEnvoi"`   // reste a envoyer (sans ce qui est deja sur la boite)
	DejaEnvoyees  int   `json:"dejaEnvoyees"`  // histoires ajoutees dont le son est deja sur la boite
	DureeSecondes int64 `json:"dureeSecondes"` // envoi, d'apres le dernier debit mesure ; -1 si inconnue
}

// ResumerSynchro prepare l'arbre exactement comme la publication (preparerArbre,
// sur l'arbre de la boite en cache, sans reseau) et decrit la difference. La
// publication relit ensuite la boite : ses garde-fous restent les seuls juges.
func (a *App) ResumerSynchro(mac string) (ResumeSync, error) {
	travail, err := lireTravail(mac)
	if err != nil {
		return ResumeSync{Ajouts: []HistoireResume{}, Retraits: []HistoireResume{}, DureeSecondes: -1}, err
	}
	return resumer(mac, travail)
}

// resumer : ResumerSynchro pour un arbre de travail donne.
func resumer(mac string, travail []byte) (ResumeSync, error) {
	r := ResumeSync{Ajouts: []HistoireResume{}, Retraits: []HistoireResume{}, DureeSecondes: -1}
	brut, err := store.Load(ficArbre(mac))
	if err != nil {
		return r, errDetail("err_resume", err)
	}
	// Deux decodages : la preparation peut modifier l'arbre qu'on lui donne.
	var reel, avant []*playlist.Node
	if err := json.Unmarshal(brut, &reel); err != nil {
		return r, errDetail("err_resume", err)
	}
	if err := json.Unmarshal(brut, &avant); err != nil {
		return r, errDetail("err_resume", err)
	}
	prep, err := preparerArbre(reel, travail)
	if err != nil {
		return r, err
	}
	comparerArbres(&r, avant, prep.publie)

	tailles := taillesParUUID(mac)
	connus := inventaireBoite(mac)
	hAvant, hApres := playlist.Histoires(avant), playlist.Histoires(prep.publie)
	lister(prep.publie, func(n, parent *playlist.Node) {
		if hApres[n.UUID] && !hAvant[n.UUID] {
			t := tailleMediaLib(n.UUID)
			r.Ajouts = append(r.Ajouts, HistoireResume{Titre: n.Title, Parent: titreDe(parent), Octets: t})
			r.OctetsAjout += t
			if ext := library.ExtensionAudio(n.UUID); ext != "" {
				ta, e := store.Size(library.CheminAudio(n.UUID, ext))
				if surBoite, ok := connus[n.UUID+"."+ext]; ok && e == nil && int64(surBoite) == ta {
					r.DejaEnvoyees++
				}
			}
		}
	})
	lister(avant, func(n, parent *playlist.Node) {
		if hAvant[n.UUID] && !hApres[n.UUID] {
			r.Retraits = append(r.Retraits, HistoireResume{Titre: n.Title, Parent: titreDe(parent), Octets: tailles[n.UUID]})
			r.OctetsRetrait += tailles[n.UUID]
		}
	})
	for _, im := range prep.images {
		if !slices.Contains(prep.nouveaux, im.uuid) {
			r.Illustrations++
		}
	}
	r.Menage = len(effacementsAFaire(mac, nil, playlist.UUIDs(prep.publie))) > 0
	r.OctetsEnvoi = octetsAEnvoyer(fichiersPrevus(prep), connus)
	if r.OctetsEnvoi < 1<<20 {
		r.DureeSecondes = 0 // quelques images au plus : pas besoin de mesure
	} else if d := lireDebit(mac); d > 0 {
		r.DureeSecondes = int64(float64(r.OctetsEnvoi) / d)
	}
	return r, nil
}

func titreDe(n *playlist.Node) string {
	if n == nil {
		return ""
	}
	return n.Title
}

// lister parcourt l'arbre hors categories systeme (gerees par la boite, elles
// repetent des histoires rangees ailleurs), chaque uuid une seule fois.
func lister(arbre []*playlist.Node, fn func(n, parent *playlist.Node)) {
	vus := map[string]bool{}
	var walk func(ns []*playlist.Node, parent *playlist.Node)
	walk = func(ns []*playlist.Node, parent *playlist.Node) {
		for _, n := range ns {
			if n == nil || (parent == nil && playlist.EstCategorieSysteme(n.Title)) {
				continue
			}
			if !vus[n.UUID] {
				vus[n.UUID] = true
				fn(n, parent)
			}
			walk(n.Children, n)
		}
	}
	walk(arbre, nil)
}

// comparerArbres releve les differences autres que les histoires elles-memes.
func comparerArbres(r *ResumeSync, avant, apres []*playlist.Node) {
	type place struct {
		titre, parent string
		dossier       bool
		radio         bool
	}
	relever := func(arbre []*playlist.Node) (map[string]place, []string) {
		m, ordre := map[string]place{}, []string{}
		lister(arbre, func(n, parent *playlist.Node) {
			p := place{titre: n.Title, dossier: n.Children != nil, radio: n.Webradio != 0}
			if parent != nil {
				p.parent = parent.UUID
				p.radio = p.radio || m[parent.UUID].radio
			}
			m[n.UUID] = p
			ordre = append(ordre, n.UUID)
		})
		return m, ordre
	}
	a, ordreA := relever(avant)
	b, ordreB := relever(apres)
	communs := func(ordre []string, autre map[string]place) []string {
		return slices.DeleteFunc(ordre, func(u string) bool { _, ok := autre[u]; return !ok })
	}
	for u, p := range b {
		q, ok := a[u]
		switch {
		case !ok && p.radio:
			r.Radios = true
		case !ok && p.dossier:
			r.DossiersAjoutes++
		case ok && p.titre != q.titre:
			r.Renommages++
		}
		if ok && p.parent != q.parent {
			r.Deplacements = true
		}
	}
	for u, q := range a {
		if _, ok := b[u]; ok {
			continue
		}
		if q.radio {
			r.Radios = true
		} else if q.dossier {
			r.DossiersRetires++
		}
	}
	if !slices.Equal(communs(ordreA, b), communs(ordreB, a)) {
		r.Deplacements = true
	}
}

// fichiersPrevus : ce que la publication enverra pour cet arbre, hors arbre
// lui-meme (quelques Ko) et medias perdus par la boite (connus en ligne seulement).
func fichiersPrevus(p arbrePrepare) []fichierEnvoi {
	var out []fichierEnvoi
	couverts := map[string]bool{}
	for _, im := range p.images {
		couverts[im.uuid] = true
		out = append(out, fichierEnvoi{Nom: im.uuid + ".jpg", Taille: int64(len(im.data))})
	}
	ajouter := func(nom, source string) {
		if t, err := store.Size(source); err == nil {
			out = append(out, fichierEnvoi{Nom: nom, Taille: t})
		}
	}
	for _, u := range p.nouveaux {
		if ext := library.ExtensionAudio(u); ext != "" {
			ajouter(u+"."+ext, library.CheminAudio(u, ext))
		}
		if !couverts[u] { // sinon, image choisie dans l'arbre : deja comptee
			ajouter(u+".jpg", library.CheminIllustration(u))
		}
	}
	return out
}

// octetsAEnvoyer : octets a transferer, sans les fichiers deja sur la boite a la
// meme taille (synchronisation arretee ou coupee).
func octetsAEnvoyer(envois []fichierEnvoi, connus map[string]uint32) int64 {
	var n int64
	for _, e := range envois {
		if t, ok := connus[e.Nom]; !ok || int64(t) != e.Taille {
			n += e.Taille
		}
	}
	return n
}

// --- Debit mesure ---

func ficDebit(mac string) string { return dirCacheBoite(mac) + "/debit.json" }

// volumeMesure : en dessous, la mesure ne veut rien dire (temps de mise en route).
const volumeMesure = 1 << 20

// noterDebit retient le debit d'un envoi, en octets par seconde.
func noterDebit(mac string, octets int64, duree time.Duration) {
	if octets < volumeMesure || duree <= 0 {
		return
	}
	d, err := json.Marshal(float64(octets) / duree.Seconds())
	if err == nil {
		err = store.Save(ficDebit(mac), d)
	}
	if err != nil {
		log.Printf("publication %s : debit non retenu (%v)", mac, err)
	}
}

func lireDebit(mac string) float64 {
	var v float64
	if d, err := store.Load(ficDebit(mac)); err == nil {
		_ = json.Unmarshal(d, &v) // absent ou abime : duree inconnue
	}
	return v
}

// --- Arret demande ---

// ArreterSynchro demande l'arret de la synchronisation en cours. Il a lieu entre
// deux fichiers : couper au milieu laisserait la boite attendre la suite. Sans
// effet une fois la nouvelle liste partie, la synchronisation va alors au bout.
// Remis a zero au debut de chaque publication.
func (a *App) ArreterSynchro() { a.arretSync.Store(true) }

// siArret renvoie l'erreur "arretee" si l'utilisateur l'a demande. La liste en
// place sur la boite n'a pas change, et les editions restent en attente.
func (a *App) siArret(mac string) error {
	if !a.arretSync.Load() {
		return nil
	}
	log.Printf("publication %s : arretee a la demande de l'utilisateur", mac)
	return errIHM("err_sync_arretee")
}

// noterEnvoi retient, avant son envoi, le media d'un contenu que la boite ne
// reference pas encore. Si la synchronisation s'arrete la et que l'ajout est
// ensuite abandonne, la suivante l'effacera (effacementsAFaire) ; sinon il
// resterait sur la carte pour toujours.
func noterEnvoi(mac, nom string) {
	if noms := lireEffacements(mac); !slices.Contains(noms, nom) {
		noterEffacements(mac, append(noms, nom))
	}
}
