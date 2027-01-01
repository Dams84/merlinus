// Fenetre "Liberer de l'espace" : les histoires de la boite par taille, a cocher
// pour les retirer a la prochaine synchronisation. Rien n'est envoye ici.

import { t, plur } from './i18n.js';
import { esc, escAttr, icone, msgErreur } from './composants.js';
import { fmtOctets } from './format.js';
import { gererFenetre } from './fenetre.js';
import { contientMots } from './bibliotheque.js';
import { grouper } from './retraits.js';

// ouvrirLiberation : resout une Map uuid -> a retirer ? (les seuls changements),
// ou null si annule. charger() -> histoiresPresentes ; libre : octets libres.
export function ouvrirLiberation(hote, { nom, libre, estFavori, charger }) {
  return new Promise((fin) => {
    const avant = document.activeElement;
    const fond = document.createElement('div');
    fond.className = 'modal-back confirmation liberer';
    const vueBtn = (v, ico) => '<button type="button" data-vue="' + v + '" aria-pressed="false">' + icone(ico) + esc(t('ihm_liberer_vue_' + v)) + '</button>';
    fond.innerHTML = '<div class="onb" role="dialog" aria-modal="true" aria-labelledby="libTitre"><div class="inner">'
      + '<h3 id="libTitre">' + esc(t('ihm_liberer_titre', { nom })) + '</h3><p class="sub">' + esc(t('ihm_liberer_intro')) + '</p>'
      + '<div class="lib-outils" hidden><div class="search">' + icone('search', 'mag') + '<input type="search" data-cherche placeholder="' + escAttr(t('ihm_perso_cherche')) + '" aria-label="' + escAttr(t('ihm_perso_cherche')) + '"></div>'
      + '<div class="seg" role="group" aria-label="' + escAttr(t('ihm_perso_vue')) + '">' + vueBtn('histoires', 'list') + vueBtn('series', 'folder') + '</div></div>'
      + '<div class="lib-tete" hidden><label><input type="checkbox" data-tout><span></span></label>'
      + '<label><input type="checkbox" data-cochees><span>' + esc(t('ihm_liberer_cochees')) + '</span></label></div>'
      + '<div class="lib-liste" data-liste><p class="sub">' + esc(t('ihm_liberer_chargement')) + '</p></div>'
      + '<div class="lib-bilan" role="status" hidden><b></b><span></span><small></small></div>'
      + '<div class="wifi-actions"><button class="opt-btn" type="button" data-non>' + esc(t('ihm_cancel')) + '</button>'
      + '<button class="sync-btn" type="button" data-oui disabled>' + esc(t('ihm_liberer_ok')) + '</button></div></div></div>';
    hote.appendChild(fond);
    const q = (s) => fond.querySelector(s);
    const liste = q('[data-liste]'), champ = q('[data-cherche]'), tout = q('[data-tout]'), cochees = q('[data-cochees]'), oui = q('[data-oui]');
    let histoires = [], parUuid = new Map(), visibles = [], ordre = [], dernier = '', vue = 'histoires', ouvert = true;
    const choix = new Set(), deplies = new Set();
    const clore = (r) => { ouvert = false; liberer(); fond.remove(); if (avant && avant.isConnected) avant.focus(); fin(r); };
    const liberer = gererFenetre(fond, () => clore(null));
    const poids = (o) => (o > 0 ? fmtOctets(o) : t('ihm_liberer_taille_inconnue'));
    const jauge = (o, max) => '<span class="lib-jauge" aria-hidden="true"><i style="width:' + (max > 0 ? Math.max(1, Math.round((o / max) * 100)) : 0) + '%"></i></span>';

    function ligne(h, max, dansGroupe) {
      const sous = dansGroupe ? '' : h.chemin.join(' › ');
      return '<label class="lib-ligne' + (dansGroupe ? ' sous' : '') + '"><input type="checkbox" data-u="' + escAttr(h.uuid) + '">'
        + '<span class="lib-nom"><b>' + esc(h.titre) + '</b>' + (sous ? '<small>' + esc(sous) + '</small>' : '') + '</span>'
        + (estFavori(h.uuid) ? '<span class="lib-fav" role="img" aria-label="' + escAttr(t('ihm_fav_titre')) + '" title="' + escAttr(t('ihm_fav_titre')) + '">♥</span>' : '')
        + (h.surPC ? '' : '<span class="lib-seule">' + esc(t('ihm_liberer_seule')) + '</span>')
        + jauge(h.octets, max) + '<span class="lib-taille">' + esc(poids(h.octets)) + '</span></label>';
    }
    function groupe(g, max, deplie) {
      return '<div class="lib-ligne lib-groupe"><input type="checkbox" data-g="' + escAttr(g.id) + '" aria-label="' + escAttr(t('ihm_perso_sel_un', { nom: g.nom })) + '">'
        + '<button type="button" class="lib-nom" data-deplier="' + escAttr(g.id) + '" aria-expanded="' + deplie + '"><b>' + esc(g.nom) + '</b><small>'
        + esc((g.parent ? g.parent + ' · ' : '') + plur(g.histoires.length, 'ihm_arbre_hist_un', 'ihm_arbre_hist_n')) + '</small></button>'
        + jauge(g.octets, max) + '<span class="lib-taille">' + esc(poids(g.octets)) + '</span></div>'
        + (deplie ? g.histoires.map((h) => ligne(h, max, true)).join('') : '');
    }
    let groupes = [];
    function rendre() {
      visibles = histoires.filter((h) => (!cochees.checked || choix.has(h.uuid)) && contientMots(h.titre + ' ' + h.chemin.join(' '), champ.value));
      const max = (l) => l.reduce((m, x) => Math.max(m, x.octets), 0);
      if (vue === 'series') {
        groupes = grouper(visibles);
        const m = max(groupes);
        liste.innerHTML = groupes.map((g) => groupe(g, m, deplies.has(g.id))).join('');
        ordre = groupes.flatMap((g) => (deplies.has(g.id) ? g.histoires : []));
      } else {
        const m = max(visibles);
        liste.innerHTML = visibles.map((h) => ligne(h, m, false)).join('');
        ordre = visibles;
      }
      if (!visibles.length) liste.innerHTML = '<p class="sub">' + esc(t(histoires.length ? 'ihm_perso_rien' : 'ihm_liberer_vide')) + '</p>';
      fond.querySelectorAll('[data-vue]').forEach((b) => b.setAttribute('aria-pressed', String(b.dataset.vue === vue)));
      cocher();
    }
    // cocher : met les cases et le bilan a jour sans toucher au defilement.
    function cocher() {
      const etat = (c, l) => { const n = l.filter((h) => choix.has(h.uuid)).length; c.checked = n > 0 && n === l.length; c.indeterminate = n > 0 && n < l.length; };
      liste.querySelectorAll('[data-u]').forEach((c) => { c.checked = choix.has(c.dataset.u); });
      liste.querySelectorAll('[data-g]').forEach((c) => etat(c, groupes.find((g) => g.id === c.dataset.g).histoires));
      etat(tout, visibles); tout.disabled = !visibles.length;
      tout.nextElementSibling.textContent = t('ihm_perso_sel_tout') + ' (' + visibles.length + ')';
      const l = histoires.filter((h) => choix.has(h.uuid)), o = l.reduce((s, h) => s + h.octets, 0), seules = l.filter((h) => !h.surPC).length;
      q('.lib-bilan b').textContent = l.length ? plur(l.length, 'ihm_liberer_bilan_un', 'ihm_liberer_bilan_n') : t('ihm_liberer_aucune');
      q('.lib-bilan span').textContent = o > 0 ? t('ihm_liberer_gain', { o: fmtOctets(o), libre: fmtOctets(libre + o) }) : '';
      q('.lib-bilan small').textContent = seules ? plur(seules, 'ihm_liberer_seules_un', 'ihm_liberer_seules_n') : '';
      oui.disabled = !changements().size;
    }
    const changements = () => new Map(histoires.filter((h) => h.retiree !== choix.has(h.uuid)).map((h) => [h.uuid, choix.has(h.uuid)]));
    const poser = (l, on) => { for (const h of l) { if (on) choix.add(h.uuid); else choix.delete(h.uuid); } };

    liste.addEventListener('click', (e) => {
      const d = e.target.closest('[data-deplier]');
      if (d) {
        const id = d.dataset.deplier;
        if (!deplies.delete(id)) deplies.add(id);
        rendre();
        const b = [...liste.querySelectorAll('[data-deplier]')].find((x) => x.dataset.deplier === id); if (b) b.focus({ preventScroll: true });
        return;
      }
      const g = e.target.closest('[data-g]'), c = e.target.closest('[data-u]');
      if (g) poser(groupes.find((x) => x.id === g.dataset.g).histoires, g.checked);
      else if (c) {
        // Maj : toute la plage depuis la derniere histoire cochee.
        const h = parUuid.get(c.dataset.u), i = ordre.indexOf(h), j = e.shiftKey ? ordre.findIndex((x) => x.uuid === dernier) : -1;
        poser(j < 0 ? [h] : ordre.slice(Math.min(i, j), Math.max(i, j) + 1), c.checked);
        dernier = h.uuid;
      } else return;
      cocher();
    });
    tout.addEventListener('change', () => { poser(visibles, tout.checked); cocher(); });
    cochees.addEventListener('change', rendre);
    champ.addEventListener('input', rendre);
    fond.querySelectorAll('[data-vue]').forEach((b) => b.addEventListener('click', () => { vue = b.dataset.vue; rendre(); }));
    q('[data-non]').addEventListener('click', () => clore(null));
    oui.addEventListener('click', () => clore(changements()));
    fond.addEventListener('mousedown', (e) => { if (e.target === fond) clore(null); });
    q('[data-non]').focus();

    (async () => {
      try { histoires = await charger(); } catch (e) { if (ouvert) liste.innerHTML = '<div class="sync-msg err">' + esc(msgErreur(e)) + '</div>'; return; }
      if (!ouvert) return;
      parUuid = new Map(histoires.map((h) => [h.uuid, h]));
      for (const h of histoires) if (h.retiree) choix.add(h.uuid);
      for (const s of ['.lib-outils', '.lib-tete', '.lib-bilan']) q(s).hidden = !histoires.length;
      rendre();
      if (histoires.length) champ.focus();
    })();
  });
}
