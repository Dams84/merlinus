// Retrait de plusieurs histoires a la fois, sans affichage : ce que l'arbre de
// travail contient de present sur la boite, et le marquage "a retirer".

const estConteneur = (n) => Array.isArray(n.child);
const titre = (n) => n._titre || n.title || '';

// histoiresPresentes : histoires de l'arbre connues de la boite, les plus lourdes
// d'abord. infos : HistoireSurBoite[] du Go. Une histoire rangee a deux endroits
// n'apparait qu'une fois ; elle n'est "a retirer" que si elle l'est partout, sa
// place n'etant liberee qu'alors.
export function histoiresPresentes(arbre, infos) {
  const connues = new Map(infos.map((i) => [i.uuid, i]));
  const out = new Map();
  const visiter = (ns, parents, rem) => {
    for (const n of ns) {
      if (n.webradio) continue;
      const r = rem || !!n._rem;
      if (estConteneur(n)) { visiter(n.child, [...parents, n], r); continue; }
      const i = connues.get(n.uuid); if (!i) continue;
      const deja = out.get(n.uuid);
      if (deja) { deja.retiree = deja.retiree && r; continue; }
      const p = parents[parents.length - 1];
      out.set(n.uuid, { uuid: n.uuid, titre: titre(n), groupe: p ? p.uuid : '', chemin: parents.map(titre), octets: i.octets || 0, surPC: !!i.surPC, retiree: r });
    }
  };
  visiter(arbre, [], false);
  return [...out.values()].sort(parTaille);
}

const parTaille = (a, b) => b.octets - a.octets || String(a.titre || a.nom).localeCompare(String(b.titre || b.nom), undefined, { numeric: true, sensitivity: 'base' });

// grouper : une entree par serie (ou categorie, pour une histoire sans serie),
// la plus lourde d'abord.
export function grouper(histoires) {
  const g = new Map();
  for (const h of histoires) {
    if (!g.has(h.groupe)) g.set(h.groupe, { id: h.groupe, nom: h.chemin[h.chemin.length - 1] || '', parent: h.chemin.slice(0, -1).join(' › '), octets: 0, histoires: [] });
    const x = g.get(h.groupe);
    x.octets += h.octets; x.histoires.push(h);
  }
  return [...g.values()].sort(parTaille);
}

// marquerRetraits applique choix (Map uuid -> a retirer ?) a l'arbre de travail,
// sur place ; une histoire absente de choix garde son etat. Une serie dont tout
// part est retiree avec ses histoires ; une categorie reste, meme vide, sauf si
// elle etait deja a retirer. Garder une histoire d'un dossier a retirer garde le
// dossier : le retrait redescend sur ses autres histoires.
export function marquerRetraits(arbre, choix) {
  const poser = (n, rem) => { if (rem) n._rem = true; else delete n._rem; };
  const visiter = (n, niveau, herite) => {
    if (n.webradio) return;
    const rem = herite || !!n._rem;
    if (!estConteneur(n)) { poser(n, choix.has(n.uuid) ? choix.get(n.uuid) : rem); return; }
    for (const c of n.child) visiter(c, niveau + 1, rem);
    const tout = n.child.every((c) => c._rem);
    const retirer = tout && (rem || (niveau > 0 && n.child.length > 0 && !n._new));
    poser(n, retirer);
    if (retirer) for (const c of n.child) delete c._rem; // le dossier emporte son contenu
  };
  for (const n of arbre) visiter(n, 0, false);
}
