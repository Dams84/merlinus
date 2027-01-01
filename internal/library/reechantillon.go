package library

import (
	"fmt"
	"math"
)

// Changement de cadence d'un FLAC vers celles du MP3 (32, 44,1 ou 48 kHz) : un
// fichier "haute definition" est en 88,2, 96 ou 192 kHz.

// cadenceMP3 choisit la cadence du MP3 : celle du FLAC si le MP3 l'accepte,
// sinon 44,1 kHz pour sa famille et 48 kHz pour toutes les autres.
func cadenceMP3(cadence int) (int, error) {
	if cadence == 32000 || cadence == 44100 || cadence == 48000 {
		return cadence, nil
	}
	if cadence >= 8000 && cadence <= 384000 {
		sortie := 48000
		if cadence%11025 == 0 {
			sortie = 44100
		}
		// Une cadence sans rapport simple avec la sortie (ex. 47 999 Hz)
		// demanderait un filtre demesure.
		if l, _, demi := dimensionsFiltre(cadence, sortie); l*2*demi <= 1<<21 {
			return sortie, nil
		}
	}
	return 0, fmt.Errorf("FLAC a %d Hz non pris en charge", cadence)
}

// reechantillonneur : filtre sinus cardinal fenetre, pour un canal. Il garde la
// fin de chaque bloc : le resultat ne depend pas du decoupage en blocs.
type reechantillonneur struct {
	l, m    int       // cadence sortie / entree, reduite
	demi    int       // demi-largeur du filtre, en echantillons d'entree
	noyau   []float32 // l phases de 2*demi coefficients
	tampon  []float32
	base    int  // rang de l'echantillon d'entree tampon[0]
	sortis  int  // echantillons produits
	recus   int  // echantillons d'entree recus
	inchang bool // meme cadence : rien a faire
}

// lobes : lobes du sinus cardinal de chaque cote.
const lobes = 24

// coupureFiltre : juste sous la moitie de la plus basse des deux cadences, pour
// ne pas replier les ultrasons dans l'audible (1 = moitie de l'entree).
func coupureFiltre(entree, sortie int) float64 {
	return 0.94 * math.Min(1, float64(sortie)/float64(entree))
}

// dimensionsFiltre : rapport sortie/entree reduit (l/m) et demi-largeur.
func dimensionsFiltre(entree, sortie int) (l, m, demi int) {
	g, b := entree, sortie
	for b != 0 {
		g, b = b, g%b
	}
	return sortie / g, entree / g, int(math.Ceil(lobes / coupureFiltre(entree, sortie)))
}

func nouveauReechantillonneur(entree, sortie int) *reechantillonneur {
	r := &reechantillonneur{inchang: entree == sortie}
	if r.inchang {
		return r
	}
	r.l, r.m, r.demi = dimensionsFiltre(entree, sortie)
	coupure := coupureFiltre(entree, sortie)
	larg := 2 * r.demi
	r.noyau = make([]float32, r.l*larg)
	for p := range r.l {
		ligne := r.noyau[p*larg : (p+1)*larg]
		somme := 0.0
		vals := make([]float64, larg)
		for i := range vals {
			x := float64(i-r.demi+1) - float64(p)/float64(r.l)
			y := x / float64(r.demi)
			if math.Abs(y) >= 1 {
				continue
			}
			s := 1.0
			if x != 0 {
				s = math.Sin(math.Pi*coupure*x) / (math.Pi * coupure * x)
			}
			vals[i] = s * (0.42 + 0.5*math.Cos(math.Pi*y) + 0.08*math.Cos(2*math.Pi*y)) // Blackman
			somme += vals[i]
		}
		for i, v := range vals {
			ligne[i] = float32(v / somme)
		}
	}
	r.tampon = make([]float32, r.demi) // silence avant le debut
	r.base = -r.demi
	return r
}

// traiter avale un bloc et renvoie ce qui peut deja en etre produit. fin : plus
// rien ne suivra, tout sortir. Le resultat n'est valable que jusqu'a l'appel
// suivant.
func (r *reechantillonneur) traiter(bloc []float32, fin bool) []float32 {
	if r.inchang {
		return bloc
	}
	r.tampon = append(r.tampon, bloc...)
	r.recus += len(bloc)
	total := math.MaxInt
	if fin {
		r.tampon = append(r.tampon, make([]float32, r.demi+1)...)
		total = (r.recus*r.l + r.m - 1) / r.m
	}
	larg := 2 * r.demi
	var out []float32
	for ; r.sortis < total; r.sortis++ {
		pos := r.sortis * r.m
		debut := pos/r.l - r.demi + 1 - r.base
		if debut+larg > len(r.tampon) {
			break
		}
		ligne := r.noyau[pos%r.l*larg:][:larg]
		var s float32
		for i, v := range r.tampon[debut : debut+larg] {
			s += v * ligne[i]
		}
		out = append(out, s)
	}
	// Ne garder que ce dont la prochaine valeur aura besoin.
	if jeter := min(r.sortis*r.m/r.l-r.demi+1-r.base, len(r.tampon)); jeter > 0 {
		r.tampon = append(r.tampon[:0], r.tampon[jeter:]...)
		r.base += jeter
	}
	return out
}
