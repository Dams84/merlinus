// "Mes histoires" : recherche, filtres, tri et dossiers, sans affichage.
// Une histoire est un HistoirePerso du Go ; etatDe(uuid) donne son etat sur la
// boite active ('', 'ajout', 'boite', 'modif', 'suppr').

export const TOUTES = '*';  // vue "toutes les histoires"
export const A_RANGER = ''; // histoires sans dossier

const normaliser = (s) => String(s || '').normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase().trim();

// contientMots : tous les mots de la recherche sont dans le texte, accents et
// casse ignores. Une recherche vide accepte tout.
export function contientMots(texte, recherche) {
  const s = normaliser(texte);
  return normaliser(recherche).split(/\s+/).every((m) => s.includes(m));
}

// "a synchroniser" regroupe les changements en attente (ajout, retrait,
// image ou titre modifie).
export const FILTRES = {
  tout: () => true,
  hors: (e) => e === '',
  attente: (e) => e === 'ajout' || e === 'suppr' || e === 'modif',
  boite: (e) => e === 'boite' || e === 'modif',
};

const parTitre = (a, b) => String(a.titre).localeCompare(String(b.titre), undefined, { numeric: true, sensitivity: 'base' });
export const TRIS = {
  recent: (a, b) => (b.ajout || 0) - (a.ajout || 0) || parTitre(a, b),
  titre: parTitre,
  duree: (a, b) => (a.duree || 0) - (b.duree || 0) || parTitre(a, b),
};

// ordonner : dossiers par nom, chacun suivi de ses sous-dossiers.
export function ordonner(dossiers) {
  const nom = (a, b) => String(a.nom).localeCompare(String(b.nom), undefined, { numeric: true, sensitivity: 'base' });
  const de = (p) => dossiers.filter((d) => d.parent === p).sort(nom);
  return de('').flatMap((d) => [d, ...de(d.id)]);
}

// Un dossier montre aussi le contenu de ses sous-dossiers. Une histoire dont le
// dossier n'existe plus est a ranger, pas invisible.
export function dansDossier(h, dossier, dossiers) {
  if (dossier === TOUTES) return true;
  const d = dossiers.find((x) => x.id === h.dossier);
  if (dossier === A_RANGER) return !d;
  return !!d && (d.id === dossier || d.parent === dossier);
}

// selectionner : histoires a afficher, et nombre par filtre. Une recherche porte
// sur tous les dossiers.
export function selectionner(liste, { recherche, dossier, dossiers, filtre, tri }, etatDe) {
  const cherche = normaliser(recherche) !== '';
  const portee = liste.filter((h) => {
    return cherche ? contientMots(h.titre, recherche) : dansDossier(h, dossier, dossiers);
  });
  const nombres = {};
  for (const f of Object.keys(FILTRES)) nombres[f] = portee.filter((h) => FILTRES[f](etatDe(h.uuid))).length;
  return { visibles: portee.filter((h) => FILTRES[filtre](etatDe(h.uuid))).sort(TRIS[tri]), nombres };
}
