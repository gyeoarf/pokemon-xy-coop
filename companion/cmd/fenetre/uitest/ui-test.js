// Essais de la page de la fenêtre Coop X/Y, sans Wails (fonctions Go simulées) : node ui-test.js
// (Playwright requis). Vérifie le formulaire du Soul Link, la seconde confirmation, les icônes et le refus.
const { chromium } = require('playwright');
const assert = (c, m) => { if (!c) { console.log('ÉCHEC', m); process.exitCode = 1; } else console.log('ok', m); };
const base = {version:"0.9.20",azaharTrouve:true,rpc:true,plugins:true,pluginInstalle:true,pluginDispo:true,pluginAJour:true,jeu:"/x/X.3ds",jeuNom:"X.3ds",langue:"fr",pseudo:"T",pret:true,enCours:true,mode:"hote",journal:[],jeuxRecents:[]};
const soul = {actif:true,ami:"Léa",paires:[{lieu:"Route 2",moi:"A",ami:"B",moiEsp:1,amiEsp:4,etat:"ok"}]};
const PNG = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==";
async function page(b, st) {
  const p = await b.newPage({ viewport: { width: 760, height: 720 } });
  await p.addInitScript(([st, png]) => {
    window.appels = [];
    window.runtime = { EventsOn(n, f) { (window.ev = window.ev || {})[n] = f; } };
    const A = { Etat: async () => st, NouveauRun: async (o) => { appels.push(o); }, ArreterRun: async () => { appels.push("arreter"); }, ReprendreRun: async () => { appels.push("reprendre"); }, PreparerSuiveurs: async () => { appels.push("suiveurs"); }, BasculerSuiveur: async () => { appels.push("bascule"); return !st.suiveurCache; }, Icones: async (l) => Object.fromEntries(l.map(x => [x, png])), ExporterRun: async () => { appels.push("exporter"); return true; }, ImporterRun: async () => { appels.push("importer"); return true; }, RelanceFaite: async () => { appels.push("relance"); }, OuvrirRapports: async () => { appels.push("rapports"); }, FermerGel: async () => { appels.push("fermergel"); } };
    window.go = { main: { App: A } };
  }, [st, PNG]);
  p.on('pageerror', e => { console.log('ERREUR JS', e.message); process.exitCode = 1; });
  await p.goto('file://' + (process.argv[2] || require("path").join(__dirname, "../frontend/index.html"))); await p.waitForTimeout(300);
  return p;
}
(async () => {
  const b = await chromium.launch();
  // 1) dresseurs seuls, sans Soul Link en cours : un seul clic suffit
  let p = await page(b, {...base, soul:{actif:false}});
  await p.click('#b-run'); await p.click('#seg-alea [data-v=identique]'); assert(await p.evaluate(() => run.sauvages && run.dresseurs && run.starters && run.objets && run.ct && run.apprenants && run.talents && run.attaques && !run.legendes), "tout coché par défaut sauf légendaires");
  assert(await p.isVisible('#l-starters') && await p.evaluate(() => run.startersMode) === "", "starters avec évolutions par défaut");
  await p.click('#seg-starters [data-v=hasard]');
  assert(await p.evaluate(() => optionsRun().startersHasard) === true, "starters tout au hasard envoyé");
  for (const k of ["sauvages", "starters", "objets", "ct", "apprenants", "talents", "attaques"]) await p.click(`[data-k=${k}]`);
  assert(!(await p.isVisible('#l-starters')) && await p.evaluate(() => optionsRun().startersHasard) === false, "choix des starters caché sans starters");
  assert(await p.isVisible('#l-megas') && !(await p.isVisible('#l-fixes')), "méga visible avec les dresseurs, légendaires fixes cachés sans starters");
  await p.click('#seg-megas [data-v=echange]');
  assert(await p.evaluate(() => run.paires) === "", "paires libres par défaut");
  await p.click('#seg-paires [data-v=strict]');
  await p.click('#b-creer'); await p.waitForTimeout(100);
  let a = await p.evaluate(() => appels);
  assert(a.length === 1 && a[0].aleatoire === "identique" && a[0].sauvages === false && a[0].dresseurs === true && a[0].megas === "echange" && a[0].paires === "strict", "dresseurs seuls et paires strictes envoyés : " + JSON.stringify(a[0]));
  // clic sur le « i » d'une case : ne la coche pas
  await p.click('#b-run'); const avant = await p.evaluate(() => run.objets);
  await p.click('[data-k=objets] .info'); assert(avant === await p.evaluate(() => run.objets), "le « i » ne coche pas la case");
  await p.close();
  // 1b) rapport de gel : bandeau caché, puis montré par l'événement, bouton qui ouvre le dossier
  p = await page(b, {...base, soul:{actif:false}});
  assert(!(await p.isVisible('#gel')), "pas de bandeau de gel au départ");
  await p.evaluate(() => window.ev.gel("/x/rapports/gel-1.txt"));
  assert(await p.isVisible('#gel'), "bandeau de gel affiché");
  await p.click('#b-gel'); await p.waitForTimeout(50);
  assert(!(await p.isVisible('#gel')) && (await p.evaluate(() => appels)).includes("rapports"), "« Ouvrir le dossier » ouvre les rapports et retire le bandeau");
  await p.close();
  // 2) Recommencer : seconde confirmation
  p = await page(b, {...base, soul});
  await p.waitForTimeout(200);
  assert(await p.isVisible('img.ico'), "icônes affichées (Icones appelé)");
  assert(!(await p.isVisible('#soul-seuls')), "aucun Pokémon seul : rien d'affiché");
  await p.evaluate(() => afficherSoul({...soul, seuls: ["Grenousse"]}));
  assert((await p.textContent('#soul-seuls')).startsWith("Sans leur partenaire : Grenousse"), "Pokémon sans son partenaire affiché");
  await p.evaluate(s => afficherSoul(s), soul);
  await p.click('#b-run'); await p.click('#b-creer');
  assert(await p.isVisible('#confirme') && (await p.evaluate(() => appels.length)) === 0, "confirmation demandée, rien envoyé");
  await p.click('#b-non'); assert(!(await p.isVisible('#form-run')) && (await p.evaluate(() => appels.length)) === 0, "« Non » ne change rien");
  await p.click('#b-run'); await p.click('#b-creer'); await p.click('#b-oui'); await p.waitForTimeout(100);
  assert((await p.evaluate(() => appels.length)) === 1, "« Oui, recommencer » envoie");
  await p.close();
  // 2b) à trois : une colonne par autre joueur, avec ses Pokémon
  p = await page(b, {...base, soul: {actif:true, ami:"Léa et Zoé", amis:["Léa","Zoé"], paires:[{lieu:"Route 2",moi:"A",ami:"B",moiEsp:1,amiEsp:4,etat:"attente",autres:[{nom:"B",esp:4},{nom:"Feunnec",esp:653}]}]}});
  await p.waitForTimeout(200);
  const ths = await p.$$eval('#soul-etat th', l => l.map(x => x.textContent));
  assert(ths.includes("Léa") && ths.includes("Zoé"), "à trois : colonnes Léa et Zoé (" + ths.join(" | ") + ")");
  assert((await p.textContent('#soul-etat')).includes("Feunnec"), "à trois : Pokémon de Zoé affiché");
  await p.close();
  // 3) vieux Soul Link en pause : Reprendre, Arrêter en deux clics
  p = await page(b, {...base, soul: {...soul, pause: true, cree: "30/11 22:45"}});
  assert(await p.isVisible('#soul-pause'), "Soul Link d'avant le lancement : en pause, à reprendre");
  await p.click('#b-arreter-sl'); assert((await p.evaluate(() => appels.length)) === 0, "« Arrêter » demande un second clic");
  await p.click('#b-arreter-sl'); await p.waitForTimeout(50);
  assert((await p.evaluate(() => appels[0])) === "arreter", "second clic : arrêté");
  await p.click('#b-reprendre'); await p.waitForTimeout(50);
  assert((await p.evaluate(() => appels[1])) === "reprendre", "« Reprendre »");
  await p.close();
  // 4) refus de l'hôte
  p = await page(b, {...base, refus:true, alerte:"Pas la même version de Coop X/Y : l'hôte a 0.9.20, vous 0.9.19.", soul:{actif:false}});
  assert(await p.isVisible('#alerte') && (await p.textContent('#etat-partie')).includes("Connexion refusée") && !(await p.isVisible('#soul')), "refus : bandeau, « Connexion refusée », pas de Soul Link");
  await p.close();
  // 5) Pokémon qui suit : préparation lancée seule une fois, barre pendant, prêt ensuite
  p = await page(b, {...base, enCours:false, suiveurs:"absent"});
  await p.evaluate(() => rafraichir()); await p.waitForTimeout(100);
  assert(JSON.stringify(await p.evaluate(() => appels)) === '["suiveurs"]', "préparation des Pokémon qui suivent lancée une seule fois");
  await p.evaluate(() => window.ev.suiveurs(42)); await p.waitForTimeout(50);
  assert(await p.isVisible('#suiv-barre') && (await p.textContent('#puces')).includes("42 %"), "barre de progression et pourcentage");
  await p.close();
  p = await page(b, {...base, enCours:false, suiveurs:"pret", suiveursNb:780});
  assert(!(await p.isVisible('#suiv-barre')) && (await p.evaluate(() => appels.length)) === 0, "prêt : pas de barre, rien relancé");
  if (process.env.CAPTURE_SUIV) await p.screenshot({ path: process.env.CAPTURE_SUIV });
  await p.close();
  p = await page(b, {...base, enCours:false, suiveurs:"erreur", suiveursMsg:"un autre mod remplace déjà a/0/2/1"});
  await p.click('.puce.ko'); await p.waitForTimeout(50);
  assert((await p.evaluate(() => appels)).includes("suiveurs"), "erreur : un clic relance");
  await p.close();
  // Pokémon qui suit : la pastille le cache ou le fait revenir ; un changement fait dans le jeu suit.
  p = await page(b, {...base, suiveurs:"pret", suiveursNb:700});
  assert((await p.textContent('#puce-suiveur')).includes("Pokémon qui suivent") && !(await p.textContent('#puce-suiveur')).includes("caché"), "suiveur montré");
  await p.click('#puce-suiveur'); await p.waitForTimeout(50);
  assert((await p.evaluate(() => appels)).includes("bascule") && (await p.textContent('#puce-suiveur')).includes("caché"), "un clic le cache");
  await p.click('#puce-suiveur'); await p.waitForTimeout(50);
  assert((await p.textContent('#puce-suiveur')).includes("aucun"), "deuxième clic : aucun Pokémon qui suit");
  await p.evaluate(() => ev.suiveur(false)); await p.waitForTimeout(50);
  assert(!(await p.textContent('#puce-suiveur')).includes("caché"), "montré depuis le menu du jeu : la fenêtre suit");
  await p.close();
  // 6) état de la partie : chaque ligne dit ce qui manque
  p = await page(b, {...base, mode:"invite", connecte:false, injoignable:true, jeuEtat:"attente", jeuMsg:"Lancez votre Pokémon X ou Y dans Azahar.", soul:{actif:false}});
  let t = await p.textContent('#etat-partie');
  assert(t.includes("Lancez votre Pokémon") && t.includes("Impossible de joindre l'organisateur"), "jeu pas lancé, lien injoignable : dit quoi faire");
  if (process.env.CAPTURE_ETAT) await p.screenshot({ path: process.env.CAPTURE_ETAT.replace(".png", "-attente.png") });
  await p.close();
  p = await page(b, {...base, mode:"invite", connecte:false, perdu:true, jeuEtat:"ok", jeuMsg:"Pokémon X trouvé dans Azahar.", soul:{actif:false}});
  t = await p.textContent('#etat-partie');
  assert(t.includes("son lien a changé") && t.includes("recollez"), "invité coupé depuis longtemps : dit que le lien a peut-être changé");
  await p.close();
  p = await page(b, {...base, mode:"hote", lien:"https://a-b.trycloudflare.com", connecte:true, ami:"Léa", jeuEtat:"ok", jeuMsg:"Pokémon X trouvé dans Azahar.", soul:{actif:false}});
  t = await p.textContent('#etat-partie');
  assert(t.includes("Léa est là") && t.includes("Tout est prêt"), "tout prêt : l'ami est là, consigne pour jouer");
  if (process.env.CAPTURE_ETAT) await p.screenshot({ path: process.env.CAPTURE_ETAT });
  await p.close();
  // 7) avant la partie : Créer et Rejoindre bloqués tant qu'un réglage manque
  p = await page(b, {...base, enCours:false, jeu:"", jeuNom:""});
  assert(await p.isDisabled('#b-heberger') && await p.isDisabled('#b-rejoindre') && await p.isVisible('#manque'), "jeu non choisi : Créer et Rejoindre bloqués, consigne visible");
  await p.close();
  p = await page(b, {...base, enCours:false});
  assert(!(await p.isDisabled('#b-heberger')) && !(await p.isVisible('#manque')), "tout réglé : Créer possible");
  await p.close();
  // 8) garder et reprendre un Soul Link : dans « Plus », même sans run en cours
  for (const sl of [soul, {actif:false}]) {
    p = await page(b, {...base, soul: sl});
    await p.click('#b-plus');
    await p.click('#b-exporter'); await p.click('#b-importer'); await p.waitForTimeout(100);
    a = await p.evaluate(() => appels);
    assert(a.join() === "exporter,importer", "export et reprise appelés (run " + (sl.actif ? "en cours" : "arrêté") + ") : " + a.join());
    await p.close();
  }
  // 9) bandeau « relancez le jeu » : visible, « C'est fait » le ferme
  p = await page(b, {...base, relancer: "Tirage au hasard installé. Fermez le jeu dans Azahar et relancez-le."});
  assert(await p.isVisible('#relance') && (await p.textContent('#relance-t')).includes("relancez-le"), "bandeau relancer visible");
  await p.click('#b-relance'); await p.waitForTimeout(100);
  assert((await p.evaluate(() => appels)).includes("relance"), "« C'est fait » appelé");
  await p.close();
  p = await page(b, {...base});
  assert(!(await p.isVisible('#relance')), "pas de bandeau sans relance à faire");
  await p.close();
  // 10) invité : pas de « Commencer », pas de reprise d'un fichier, une phrase à la place ; « Arrêter » reste
  p = await page(b, {...base, mode: "invite", soul: {actif: false}});
  assert(!(await p.isVisible('#b-run')) && await p.isVisible('#soul-hote'), "invité sans run : pas de Commencer, phrase sur l'organisateur");
  await p.click('#b-plus');
  assert(!(await p.isVisible('#b-importer')) && await p.isVisible('#b-exporter'), "invité : garder oui, reprendre non");
  await p.close();
  p = await page(b, {...base, mode: "invite", soul});
  assert(!(await p.isVisible('#b-run')) && !(await p.isVisible('#soul-hote')), "invité avec run : ni Recommencer ni phrase");
  await p.close();
  p = await page(b, {...base, soul: {actif: false}});
  assert(await p.isVisible('#b-run') && !(await p.isVisible('#soul-hote')), "organisateur : Commencer visible");
  await p.close();
  // 11) arrêter un Soul Link en cours : dans « Plus », deux clics ; « Revenir au jeu normal » caché pendant un run
  p = await page(b, {...base, soul});
  await p.click('#b-plus');
  assert(await p.isVisible('#b-stop') && !(await p.isVisible('#b-retirer')), "run en cours : Arrêter visible, Revenir au jeu normal caché");
  await p.click('#b-stop'); await p.waitForTimeout(50);
  assert((await p.evaluate(() => appels)).length === 0 && (await p.textContent('#b-stop')).includes("Oui"), "premier clic : demande confirmation");
  await p.click('#b-stop'); await p.waitForTimeout(100);
  assert((await p.evaluate(() => appels)).join() === "arreter", "second clic : arrêté");
  await p.close();
  p = await page(b, {...base, soul: {actif: false}});
  await p.click('#b-plus');
  assert(!(await p.isVisible('#b-stop')) && await p.isVisible('#b-retirer'), "sans run : Revenir au jeu normal visible");
  await p.close();
  await b.close();
})();
