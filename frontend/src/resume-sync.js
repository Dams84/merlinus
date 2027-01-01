// Fenetre de resume avant une synchronisation : ce qui sera ajoute, retire et
// modifie sur la boite, la taille a envoyer et la duree estimee.

import { t, plur } from './i18n.js';
import { esc, msgErreur } from './composants.js';
import { fmtOctets, fmtDuree } from './format.js';
import { gererFenetre } from './fenetre.js';

// bloc : liste d'histoires titree ; aide : phrase facultative sous le titre.
export function bloc(type, liste, octets, cleUn, cleN, aide) {
  if (!liste.length) return '';
  return '<section class="resume-bloc ' + type + '"><h4><span>' + esc(plur(liste.length, cleUn, cleN)) + '</span>'
    + (octets ? '<span>' + esc(fmtOctets(octets)) + '</span>' : '') + '</h4>' + (aide ? '<p>' + esc(aide) + '</p>' : '') + '<ul tabindex="0" aria-label="' + esc(plur(liste.length, cleUn, cleN)) + '">'
    + liste.map((h) => '<li><span>' + esc(h.titre) + '</span>' + (h.parent ? '<small>' + esc(h.parent) + '</small>' : '') + '</li>').join('')
    + '</ul></section>';
}

export function autres(r) {
  const l = [];
  const nb = (n, c) => { if (n) l.push(plur(n, 'ihm_resume_' + c + '_un', 'ihm_resume_' + c + '_n')); };
  nb(r.dossiersAjoutes, 'dossier_plus'); nb(r.dossiersRetires, 'dossier_moins');
  nb(r.renommages, 'renom'); nb(r.illustrations, 'image');
  if (r.deplacements) l.push(t('ihm_resume_rangement'));
  if (r.radios) l.push(t('ihm_resume_radios'));
  if (r.menage) l.push(t('ihm_resume_menage'));
  return l.length ? '<section class="resume-bloc"><h4>' + esc(t('ihm_resume_autres')) + '</h4><ul>' + l.map((x) => '<li>' + esc(x) + '</li>').join('') + '</ul></section>' : '';
}

function envoi(r) {
  const s = r.dureeSecondes;
  const duree = s < 0 ? t('ihm_resume_duree_inconnue') : (s < 60 ? t('ihm_resume_duree_courte') : t('ihm_resume_duree', { d: fmtDuree(Math.round(s / 60) * 60).replace(/ 0 (s|min)$/, '') }));
  const deja = r.octetsAjout > 0 && r.octetsEnvoi < r.octetsAjout * 0.99;
  return '<dl class="resume-envoi">'
    + (r.dejaEnvoyees ? '<div><dt>' + esc(t('ihm_resume_deja')) + '</dt><dd>' + esc(t('ihm_sync_deja_sur', { n: r.dejaEnvoyees, total: r.ajouts.length })) + '</dd></div>' : '')
    + '<div><dt>' + esc(t(deja ? 'ihm_resume_reste' : 'ihm_resume_envoi')) + '</dt><dd>' + esc(fmtOctets(r.octetsEnvoi)) + '</dd></div>'
    + '<div><dt>' + esc(t('ihm_resume_duree_titre')) + '</dt><dd>' + esc(duree) + '</dd></div></dl>';
}

// ouvrirResume : resout true si l'utilisateur lance la synchronisation. resume :
// objet ResumeSync, ou null avec erreur (la synchronisation reste possible, elle
// relira la boite et dira elle-meme ce qui ne va pas).
export function ouvrirResume(hote, { nom, resume: r, erreur }) {
  return new Promise((fin) => {
    const avant = document.activeElement;
    const fond = document.createElement('div');
    fond.className = 'modal-back confirmation resume';
    fond.innerHTML = '<div class="onb" role="dialog" aria-modal="true" aria-labelledby="resTitre"><div class="inner">'
      + '<h3 id="resTitre">' + esc(t('ihm_resume_titre', { nom })) + '</h3>'
      + (r ? '<div class="resume-corps">' + bloc('add', r.ajouts || [], r.octetsAjout, 'ihm_resume_ajout_un', 'ihm_resume_ajout_n')
        + bloc('rem', r.retraits || [], r.octetsRetrait, 'ihm_resume_retrait_un', 'ihm_resume_retrait_n') + autres(r) + '</div>' + envoi(r)
        : '<p class="sub">' + esc(t('ihm_resume_echec') + ' ' + msgErreur(erreur)) + '</p>')
      + '<div class="wifi-actions"><button class="opt-btn" type="button" data-non>' + esc(t('ihm_cancel')) + '</button>'
      + '<button class="sync-btn" type="button" data-oui>' + esc(t('ihm_resume_ok')) + '</button></div></div></div>';
    hote.appendChild(fond);
    const clore = (ok) => { liberer(); fond.remove(); if (avant && avant.isConnected) avant.focus(); fin(ok); };
    const liberer = gererFenetre(fond, () => clore(false));
    fond.querySelector('[data-non]').addEventListener('click', () => clore(false));
    fond.querySelector('[data-oui]').addEventListener('click', () => clore(true));
    fond.addEventListener('mousedown', (e) => { if (e.target === fond) clore(false); });
    fond.querySelector('[data-oui]').focus();
  });
}
