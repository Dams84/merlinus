package app

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"slices"
	"strings"
	"testing"

	"github.com/louis49/merlinus/internal/device"
	"github.com/louis49/merlinus/internal/library"
	"github.com/louis49/merlinus/internal/playlist"
	"github.com/louis49/merlinus/internal/store"
)

// publierEditions : publication ordinaire, sans passer par la connexion.
func (a *App) publierEditions(c *device.Client, mac string) error {
	return a.publierArbre(c, mac, false)
}

// dessin rend un arbre lisible : "Cat[H1 -H2 +H3]" (- retrait demande, + image a envoyer).
func dessin(ns []wNode) string {
	var p []string
	for _, n := range ns {
		s := titreTravail(n)
		if n.Rem {
			s = "-" + s
		}
		if n.Img != "" {
			s = "+" + s
		}
		if n.Child != nil {
			s += "[" + dessin(*n.Child) + "]"
		}
		p = append(p, s)
	}
	return strings.Join(p, " ")
}

// h, d : histoire et dossier locaux ; l'uuid est le titre.
func h(u string) wNode { return wNode{UUID: u, Title: u} }
func d(u string, enf ...wNode) wNode {
	e := append([]wNode{}, enf...)
	return wNode{UUID: u, Title: u, Child: &e}
}
func rem(w wNode) wNode                      { w.Rem = true; return w }
func neuf(w wNode) wNode                     { w.New = true; return w }
func radio(w wNode) wNode                    { w.Webradio = 1; return w }
func bh(u string) *playlist.Node             { return &playlist.Node{UUID: u, Title: u} }
func bradio(n *playlist.Node) *playlist.Node { n.Webradio = 1; return n }
func bd(u string, enf ...*playlist.Node) *playlist.Node {
	return &playlist.Node{UUID: u, Title: u, Children: append([]*playlist.Node{}, enf...)}
}

// Les noms en "m" (m1, Mcat...) sont des ajouts de Merlinus (en bibliotheque).
func TestFusionner(t *testing.T) {
	src := sourcesFusion{
		ajout: func(w wNode) bool { return strings.HasPrefix(strings.ToLower(w.UUID), "m") },
		image: func(u string) string {
			if u == "Perso" {
				return "data:"
			}
			return ""
		},
	}
	cas := []struct {
		nom                   string
		local                 []wNode
		reel                  []*playlist.Node
		attendu               string
		nouv, retab, retirees int
	}{
		{"rien de change", []wNode{d("A", h("o1"), h("m1"))}, []*playlist.Node{bd("A", bh("o1"), bh("m1"))}, "A[o1 m1]", 0, 0, 0},
		{"ajout efface : remis a sa place", []wNode{d("A", h("o1"), h("m1"), h("o2"))}, []*playlist.Node{bd("A", bh("o1"), bh("o2"))}, "A[o1 m1 o2]", 0, 1, 0},
		{"nouveaute officielle : apres sa voisine", []wNode{d("A", h("o1"), h("m1"), h("o2"))}, []*playlist.Node{bd("A", bh("o1"), bh("o3"), bh("o2"))}, "A[o1 o3 m1 o2]", 1, 1, 0},
		{"nouveaute en tete", []wNode{d("A", h("o1"))}, []*playlist.Node{bd("A", bh("o3"), bh("o1"))}, "A[o3 o1]", 1, 0, 0},
		{"deux nouveautes a la suite", []wNode{d("A", h("o1"))}, []*playlist.Node{bd("A", bh("o1"), bh("o3"), bh("o4"))}, "A[o1 o3 o4]", 2, 0, 0},
		{"retire par l'app officielle", []wNode{d("A", h("o1"), h("o2"))}, []*playlist.Node{bd("A", bh("o1"))}, "A[o1]", 0, 0, 1},
		{"categorie perso effacee, avec son image", []wNode{d("Perso", h("m1"))}, []*playlist.Node{bd("A", bh("o1"))}, "A[o1] +Perso[m1]", 1, 1, 0},
		{"categorie officielle disparue", []wNode{d("A", h("o1")), d("B", h("o2"))}, []*playlist.Node{bd("A", bh("o1"))}, "A[o1]", 0, 0, 1},
		{"serie suivie vide", []wNode{d("A", d("Mserie"))}, []*playlist.Node{bd("A")}, "A[Mserie[]]", 0, 0, 0},
		{"categorie officielle nouvelle", []wNode{d("A", h("o1"))}, []*playlist.Node{bd("A", bh("o1")), bd("B", bd("S", bh("o2")))}, "A[o1] B[S[o2]]", 1, 0, 0},
		{"conteneur nouveau autour d'un connu", []wNode{d("A", h("o1"))}, []*playlist.Node{bd("N", bd("A", bh("o1"), bh("o2")), bh("o3"))}, "N[o3] A[o1 o2]", 2, 0, 0},
		{"rangement local garde", []wNode{d("Mien", h("o1")), d("A")}, []*playlist.Node{bd("A", bh("o1"))}, "Mien[o1] A[]", 0, 0, 0},
		{"ajout en attente", []wNode{d("A", h("o1"), neuf(h("x")))}, []*playlist.Node{bd("A", bh("o1"))}, "A[o1 x]", 0, 0, 0},
		{"retrait demande", []wNode{d("A", h("o1"), rem(h("o2")))}, []*playlist.Node{bd("A", bh("o1"), bh("o2"))}, "A[o1 -o2]", 0, 0, 0},
		{"nouveaute dans une serie retiree", []wNode{d("A", rem(d("S", h("o1"))))}, []*playlist.Node{bd("A", bd("S", bh("o1"), bh("o2")))}, "A[S[-o1 o2]]", 1, 0, 0},
		{"retrait dans une categorie disparue", []wNode{d("B", rem(h("o1")))}, []*playlist.Node{bd("A", bh("o1"))}, "A[] -B[-o1]", 0, 0, 0},
		{"radio de la boite prioritaire", []wNode{radio(d("R1", d("s1")))}, []*playlist.Node{bradio(bd("R2", bd("s2")))}, "R2[s2[]]", 0, 0, 0},
		{"radio effacee : remise", []wNode{radio(d("R1", d("s1")))}, []*playlist.Node{bd("A", bh("o1"))}, "A[o1] R1[s1[]]", 1, 0, 0},
		{"station abandonnee localement", []wNode{radio(d("R1", d("s1")))}, []*playlist.Node{bradio(bd("R1", bd("s1"), bd("s0")))}, "R1[s1[]]", 0, 0, 0},
		{"categories systeme ignorees", []wNode{{UUID: "D", Title: "Dernier ajouts", Child: &[]wNode{}}, d("A", h("o1"))},
			[]*playlist.Node{{UUID: "D", Title: "Dernier ajouts", Children: []*playlist.Node{bh("o9")}}, bd("A", bh("o1"))}, "A[o1]", 0, 0, 0},
	}
	for _, c := range cas {
		t.Run(c.nom, func(t *testing.T) {
			avant, _ := json.Marshal(c.local)
			f := fusionner(c.local, c.reel, src)
			if got := dessin(f.arbre); got != c.attendu {
				t.Errorf("arbre = %s\nattendu %s", got, c.attendu)
			}
			if want := (BilanSync{c.nouv, c.retab, c.retirees}); f.bilan(nil) != want {
				t.Errorf("bilan = %+v, attendu %+v", f.bilan(nil), want)
			}
			if apres, _ := json.Marshal(c.local); !bytes.Equal(avant, apres) {
				t.Error("arbre local modifie par la fusion")
			}
		})
	}
}

// --- Avec la fausse boite ---

const pPerso = "a0000000-0000-4000-8000-000000000006"

func jpegUni(t *testing.T, c color.Color) []byte {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, 128, 128))
	for i := range 128 * 128 {
		im.Set(i%128, i/128, c)
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, im, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// apresSynchroOfficielle : Merlinus avait publie Cat[H1] et Perso[H3] ; l'app
// officielle a depuis publie son arbre (Cat[H1 H2] si nouveaute, sinon Cat[H1])
// et fait le menage de la carte. Rien n'est en attente dans Merlinus.
func apresSynchroOfficielle(t *testing.T, mac string, nouveaute bool) *fausseBoite {
	t.Helper()
	officiel := arbreReel()
	if !nouveaute {
		officiel[0].Children = officiel[0].Children[:1]
	}
	b := nouvelleFausseBoite(t)
	for _, u := range []string{pH1, pH2, pH3} {
		b.fichiers[u+".mp3"] = contenu("m"+u, 3000)
		b.fichiers[u+".jpg"] = contenu("j"+u, 500)
	}
	b.fichiers[pCat+".jpg"] = contenu("c", 500)
	b.fichiers[pPerso+".jpg"] = contenu("p", 500)
	b.poserPlaylist(officiel)
	b.nettoyer()
	if _, ok := b.fichiers[pH3+".mp3"]; ok {
		t.Fatal("la synchronisation officielle simulee n'a pas efface l'ajout")
	}

	local := arbreReel()
	local[0].Children = local[0].Children[:1]
	local = append(local, &playlist.Node{UUID: pPerso, Title: "Perso", Children: []*playlist.Node{{UUID: pH3, Title: "H3"}}})
	arbre, _ := json.Marshal(local)
	for rel, d := range map[string][]byte{
		ficArbre(mac):                   arbre,
		cheminAffichage(mac, pPerso):    jpegUni(t, color.RGBA{200, 0, 0, 255}),
		library.CheminAudio(pH3, "mp3"): contenu("h", 4000),
		library.CheminIllustration(pH3): contenu("i", 600),
	} {
		if err := store.Save(rel, d); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

func TestRetablirAjouts(t *testing.T) {
	for i, nouveaute := range []bool{false, true} {
		mac := boiteVierge(t, "02:00:00:00:6a:0"+string(rune('1'+i)))
		b := apresSynchroOfficielle(t, mac, nouveaute)
		if err := NewApp().publierArbre(b.connecter(), mac, true); err != nil {
			t.Fatalf("nouveaute=%v : %v", nouveaute, err)
		}
		f := playlist.Feuilles(b.arbreAdopte())
		if !f[pH1] || !f[pH3] || f[pH2] != nouveaute {
			t.Errorf("nouveaute=%v : histoires sur la boite = %v", nouveaute, f)
		}
		if !bytes.Equal(b.fichiers[pH3+".mp3"], contenu("h", 4000)) || b.fichiers[pH3+".jpg"] == nil {
			t.Error("medias de l'ajout non renvoyes")
		}
		if b.fichiers[pPerso+".jpg"] == nil {
			t.Error("illustration de la categorie perso non renvoyee")
		}
		if nouveaute && (b.fichiers[pH2+".mp3"] == nil || !store.Has(cheminAffichage(mac, pH2))) {
			t.Error("nouveaute officielle perdue, ou son illustration non relevee")
		}
		if nouveaute && taillesParUUID(mac)[pH2] != 3500 {
			t.Errorf("taille de la nouveaute = %d, attendu 3500", taillesParUUID(mac)[pH2])
		}
		if s := b.operations("suppr "); len(s) != 0 {
			t.Errorf("rien ne devait etre supprime : %v", s)
		}
		if n := playlist.CompterFavoris(b.arbreAdopte()); n != 1 {
			t.Errorf("%d favoris", n)
		}
	}
}

// La synchronisation ordinaire n'est plus refusee quand l'app officielle a
// ajoute une histoire : elle la garde, avec les modifications en attente.
func TestPublierEditionsNouveauteOfficielle(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:6a:03")
	b := apresSynchroOfficielle(t, mac, true)
	travail := `[{"uuid":"` + pCat + `","title":"Cat","_titre":"Cat bis","child":[{"uuid":"` + pH1 + `","title":"H1"}]},
		{"uuid":"` + pPerso + `","title":"Perso","child":[{"uuid":"` + pH3 + `","title":"H3"}]}]`
	if err := store.Save(ficTravail(mac), []byte(travail)); err != nil {
		t.Fatal(err)
	}
	if err := NewApp().publierEditions(b.connecter(), mac); err != nil {
		t.Fatal(err)
	}
	arbre := b.arbreAdopte()
	if f := playlist.Feuilles(arbre); !f[pH1] || !f[pH2] || !f[pH3] {
		t.Errorf("histoires sur la boite = %v", f)
	}
	if playlist.IndexTitres(arbre)[pCat] != "Cat bis" {
		t.Error("modification en attente perdue")
	}
	if b.fichiers[pH3+".mp3"] == nil {
		t.Error("ajout remis dans la liste sans son audio")
	}
	if store.Has(ficTravail(mac)) {
		t.Error("travail non solde")
	}
}

// Une histoire de la boite absente du travail sans retrait demande n'est jamais
// perdue : elle est remise (avant : publication refusee).
func TestPublierEditionsRetraitNonDemande(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:6a:04")
	b := preparerPublication(t, mac)
	if err := store.Save(ficTravail(mac), []byte(`[{"uuid":"`+pCat+`","title":"Cat","child":[{"uuid":"`+pH1+`","title":"H1"}]}]`)); err != nil {
		t.Fatal(err)
	}
	if err := NewApp().publierEditions(b.connecter(), mac); err != nil {
		t.Fatal(err)
	}
	if !playlist.Feuilles(b.arbreAdopte())[pH2] || b.fichiers[pH2+".mp3"] == nil {
		t.Error("histoire perdue sans retrait demande")
	}
}

// Sans dernier arbre connu, retablir republie la boite a l'identique.
func TestRetablirAjoutsSansArbreConnu(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:6a:05")
	b := apresSynchroOfficielle(t, mac, true)
	_ = store.Remove(ficArbre(mac))
	if err := NewApp().publierArbre(b.connecter(), mac, true); err != nil {
		t.Fatal(err)
	}
	if f := playlist.Feuilles(b.arbreAdopte()); !f[pH1] || !f[pH2] || f[pH3] {
		t.Errorf("histoires sur la boite = %v", f)
	}
}

// Un envoi qui echoue laisse la boite et l'arbre connu intacts : on peut relancer.
func TestRetablirAjoutsEchecPuisReprise(t *testing.T) {
	mac := boiteVierge(t, "02:00:00:00:6a:06")
	b := apresSynchroOfficielle(t, mac, true)
	avant := b.fichiers["pl_enc.bin"]
	b.refusUpload[pH3+".mp3"] = true
	if err := NewApp().publierArbre(b.connecter(), mac, true); cleErreur(err) != "err_envoi_echoue" {
		t.Fatalf("err_envoi_echoue attendue, obtenu %v", err)
	}
	if !bytes.Equal(b.fichiers["pl_enc.bin"], avant) || slices.Contains(b.operations("get "), "get check_playlist.cmd") {
		t.Error("liste de la boite modifiee malgre l'echec")
	}
	b.refusUpload = map[string]bool{}
	if err := NewApp().publierArbre(b.connecter(), mac, true); err != nil {
		t.Fatal(err)
	}
	if !playlist.Feuilles(b.arbreAdopte())[pH3] || b.fichiers[pH3+".mp3"] == nil {
		t.Error("ajout non retabli a la reprise")
	}
}

func TestBilanCompteLesAudiosRenvoyes(t *testing.T) {
	f := fusion{retablies: map[string]bool{"a": true}}
	if got := f.bilan(map[string]bool{"a.mp3": true, "b.aac": true, "c.jpg": true}); got.Retablies != 2 {
		t.Errorf("retablies = %d, attendu 2", got.Retablies)
	}
}
